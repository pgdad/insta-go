;; Adds the answers of the original instaparse to the cases written by the Go
;; program in this directory. See README.md.
;;
;;   clojure ... -M gen.clj < cases.jsonl > corpus.jsonl

(ns gen
  (:require [clojure.data.json :as json]
            [clojure.string :as str]
            [instaparse.core :as insta]
            [instaparse.failure :as fail]
            [instaparse.gll :as gll])
  (:import (java.util.concurrent Callable Executors Future)))

(def threads 8)

;; The most parses to record of one text.
(def cap 40)

;; How long to look for them, in steps of the parsing engine. Unlike a time
;; limit this has the same effect every time.
(def max-steps 40000)

(def ^ThreadLocal steps-left (ThreadLocal.))

(def exhausted (Exception. "too many steps"))

(alter-var-root #'gll/step
  (fn [step]
    (fn [stack]
      (let [^longs left (.get ^ThreadLocal steps-left)]
        (when left
          (when (zero? (aget left 0)) (throw exhausted))
          (aset left 0 (dec (aget left 0)))))
      (step stack))))

(defmacro with-limit
  "Evaluates body, or gives up and returns nil."
  [& body]
  `(try
     (.set ^ThreadLocal steps-left (long-array [max-steps]))
     (try ~@body
          (catch StackOverflowError _# nil)
          (catch Exception e# (when-not (identical? e# exhausted) (throw e#))))
     (finally (.set ^ThreadLocal steps-left nil))))

;; A second, much simpler way to find all parses. It serves to tell whether a
;; parse that only one of the implementations reports is right.
;;
;; A result is a pair [items end], and memo maps [index parser] to a set of
;; results. All sets are recomputed until none of them grows any more.

;; The limits for giving up: the size of all sets together, and the sum of that
;; over all rounds.
(def max-results 500)
(def max-work 10000)

(declare fixpoint)

(defn- results [{:keys [grammar text fail-at] :as context} memo wanted parser index]
  (let [sub (fn [p i]
              (swap! wanted conj [i p])
              (get memo [i p]))
        ;; the results of p, given that items were found between index and i
        then (fn [items i p] (for [[more end] (sub p i)] [(into items more) end]))
        {:keys [tag parsers red hide]} parser
        inner (:parser parser)
        empty-match [[] index]
        repeated (fn []
                   (loop [found #{}, new (set (sub inner index))]
                     (if (or (empty? new) (> (count found) max-results))
                       found
                       (recur (into found new)
                              (set (for [[items i] new
                                         :when (> i index)
                                         [_ end :as r] (then items i inner)
                                         :when (and (> end i) (not (found r)))]
                                     r))))))
        ;; an empty repetition contributes nothing
        plus (fn [] (map (fn [[_ end :as r]] (if (= end index) empty-match r)) (repeated)))
        found (case tag
                :epsilon [empty-match]
                :string (when (str/starts-with? (subs text index) (:string parser))
                          [[[(:string parser)] (+ index (count (:string parser)))]])
                :string-ci (let [end (+ index (count (:string parser)))]
                             (when (and (<= end (count text))
                                        (.equalsIgnoreCase ^String (:string parser) (subs text index end)))
                               [[[(:string parser)] end]]))
                :regexp (when-let [m (gll/re-match-at-front (:regexp parser) (subs text index))]
                          [[[m] (+ index (count m))]])
                :nt (sub (grammar (:keyword parser)) index)
                :alt (mapcat #(sub % index) parsers)
                :ord (into (set (sub (:parser1 parser) index)) (sub (:parser2 parser) index))
                :cat (reduce (fn [found p] (set (mapcat (fn [[items i]] (then items i p)) found)))
                             [empty-match] parsers)
                :opt (conj (set (sub inner index)) empty-match)
                :plus (plus)
                :star (conj (set (plus)) empty-match)
                :look (when (seq (sub inner index)) [empty-match])
                ;; Not monotonic, so the subject has to be finished first.
                :neg (when (empty? (fixpoint context inner index)) [empty-match]))
        end-of-text (count text)
        ;; At fail-at everything that fails matches the rest of the text. This
        ;; does not know which failures the engine will come across.
        may-fail? (and (= index fail-at)
                       (case tag
                         (:string :string-ci :regexp) (not-any? (fn [[_ end]] (= end end-of-text)) found)
                         (:epsilon :opt :look) (< index end-of-text)
                         :neg (empty? found)
                         false))
        found (cond->> found
                may-fail? (cons [[[:instaparse/failure (subs text index)]] end-of-text]))]
    (set (for [[items end] found
               :let [items (if hide [] items)]]
           [(if (= (:reduction-type red) :hiccup) [(into [(:key red)] items)] items) end]))))

(defn- fixpoint [context parser index]
  (loop [memo {[index parser] #{}}, work 0]
    (let [wanted (atom (set (keys memo)))
          new (into {} (for [[i p] (keys memo)] [[i p] (results context memo wanted p i)]))
          all (merge (zipmap @wanted (repeat #{})) new)
          size (reduce + (map count (vals all)))]
      (when (or (> size max-results) (> work max-work)) (throw exhausted))
      (if (= all memo)
        (all [index parser])
        (recur all (+ work size))))))

(defn reference-parses
  "The set of all parses as strings, or nil if there are too many. If fail-at
  is given, these are the conceivable results of a :total parse."
  [{:keys [grammar start-production]} text partial? fail-at]
  (with-limit
    (let [body (grammar start-production)
          tagged? (= :hiccup (:reduction-type (:red body)))
          found (set (for [[items end] (fixpoint {:grammar grammar :text text :fail-at fail-at} body 0)
                           :when (or partial? (= end (count text)))]
                       (pr-str (if tagged? (first items) (or (seq items) ())))))]
      (if fail-at
        (conj found (pr-str [start-production [:instaparse/failure text]])) ; the last resort
        found))))

(defn spans
  "The spans of the root and all nodes below it, parents first."
  [tree]
  (into [(insta/span tree)]
        (mapcat #(when (sequential? %) (spans %)))
        tree))

(defn all-parses
  "Collects the parses that the function start returns. They are \"complete\"
  if instaparse itself found no more."
  [start with-spans?]
  (let [found (atom [])
        done (with-limit
               (loop [trees (seq (start))]
                 (cond (nil? trees) true
                       (= cap (count @found)) false
                       :else (do (swap! found conj (first trees))
                                 (recur (next trees))))))]
    (cond-> {:trees (mapv pr-str @found)}
      (not done) (assoc :incomplete true)
      with-spans? (assoc :spans (mapv spans @found)))))

(defn reason->str [{:keys [expecting full]}]
  (str (with-out-str (fail/print-reason expecting))
       (when full " (followed by end-of-string)")))

(defn failure->map [{:keys [index line column text reason]}]
  {:index index :line line :column column :text (or text "")
   :expected (vec (sort (distinct (map reason->str reason))))})

(defn with-missed
  "Adds to the result of all-parses the parses that instaparse did not find."
  [{:keys [trees] :as found} reference]
  (if (nil? reference)
    (assoc found :unchecked true)
    (let [missed (remove (set trees) reference)]
      (when-let [wrong (seq (remove reference trees))]
        (binding [*out* *err*] (println "Not a parse according to the reference:" wrong)))
      (cond-> found
        (seq missed) (assoc :missed (vec (sort missed)))))))

(defn answer [parser enlive-parser hiding? input]
  (let [result (with-limit (parser input))
        parses (fn [mode options]
                 (let [found (all-parses #(apply insta/parses parser input options) (not= mode :partial))]
                   [mode (with-missed found (reference-parses (#'insta/unhide-parser parser (last options))
                                                              input (= mode :partial) nil))]))]
    (into {:input input}
          (concat
            [(parses :parses [:unhide nil])
             (parses :partial [:partial true :unhide nil])]
            (when hiding?
              [(parses :unhideContent [:unhide :content])
               (parses :unhideTags [:unhide :tags])
               (parses :unhideAll [:unhide :all])])
            (if (insta/failure? result)
              {:failure (failure->map result)
               :total (with-missed (all-parses #(insta/parses parser input :total true) false)
                                   (reference-parses parser input false (:index result)))}
              {:enlive (all-parses #(insta/parses enlive-parser input) false)})
            (when-not (insta/failure? result)
              (try
                (when-let [tree (with-limit (parser input :optimize :memory))]
                  {:optimized (pr-str tree)})
                (catch IndexOutOfBoundsException _
                  {:optimizedCrash true}))))))) ; a bug, see README.md

(defn evaluate [{:keys [grammar whitespace stringCI start inputs] :as case}]
  (let [ws (cond (nil? whitespace) nil
                 (str/starts-with? whitespace ":") (keyword (subs whitespace 1))
                 :else (insta/parser whitespace :no-slurp true))
        build #(apply insta/parser grammar
                      (concat [:no-slurp true :output-format %]
                              (when ws [:auto-whitespace ws])
                              (when stringCI [:string-ci true])
                              (when start [:start (keyword start)])))
        parser (build :hiccup)
        printed (str/trim-newline (pr-str parser))]
    (-> (dissoc case :inputs)
        (assoc :printed printed
               :results (mapv #(answer parser (build :enlive) (str/includes? printed "<") %)
                              inputs)))))

(let [pool (Executors/newFixedThreadPool threads)
      answers (mapv (fn [line]
                      (.submit pool ^Callable #(evaluate (json/read-str line :key-fn keyword))))
                    (line-seq (java.io.BufferedReader. *in*)))]
  (doseq [^Future answer answers]
    (println (json/write-str (.get answer) :escape-unicode false :escape-slash false)))
  (.shutdown pool))
