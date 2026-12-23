# Comparison with the original instaparse

`testdata/difftest.jsonl.gz` contains grammars, texts, and what the original
instaparse makes of them. `TestDifferential` in the root of the module checks
that this module gives the same answers. It needs neither Clojure nor Java.

The current corpus was made with instaparse 1.5.2 (commit cdc5c892) and Clojure
1.12.3. It has 25 handwritten and 1000 random grammars with 5894 texts.

## Regenerating the corpus

This takes about 15 seconds. Set `INSTAPARSE` to the absolute path of a checkout
of https://github.com/Engelberg/instaparse, and run in the root of the module:

    go run ./internal/difftest |
    clojure -Sdeps '{:deps {org.clojure/data.json {:mvn/version "2.5.1"}
                            instaparse/instaparse {:local/root "'$INSTAPARSE'"}}}' \
        -M internal/difftest/gen.clj |
    gzip -9n > testdata/difftest.jsonl.gz

The result is the same every time. To look for new differences, use other random
grammars (`-seed 2 -n 3000`), write to another file, and compare with

    go test -run Differential -v . -difftest.corpus /path/to/file

`gen.clj` limits the number of parses it collects and the steps spent on each
question. It also has its own simple and slow way to find all parses, which
serves as a referee: it lists correct parses that instaparse did not find
(`missed`), and reports on standard error if instaparse returns a wrong one.
If there are too many parses for it, usually infinitely many, the case is marked
`unchecked`, and the test only checks that we find at least as many as were
recorded.

## What is excluded

Grammars in which the subject of a negative lookahead, or an alternative of an
ordered choice other than the last, can lead back to the same expression without
consuming any input, such as `S = !S 'a'`. Instaparse gives them no
meaning. The generator detects them by their structure and leaves them out: 274
were skipped to get the 1000 random grammars of the corpus. With the flag
`-paradoxical` it generates only such grammars.

## Differences that the test accepts

- Offsets and columns are in UTF-16 units in instaparse.
- Instaparse prints `:end-of-string` where we print `end-of-string`.
- Instaparse sometimes has `nil` as the reason for a failed negative lookahead.
  We always say `NOT ...`.
- `X (followed by end-of-string)` may be missing from the expectations if plain
  `X` is among them, depending on the order of the search: an expression is not
  tried again if it was tried before, even if this time the text would have to
  end after it.
- If trees differ only in the spans of their nodes, only one of them is
  returned, and it is unspecified which. Spans are therefore only compared where
  the tree determines them.

## Mistakes of instaparse

- `:optimize :memory` can return wrong trees or throw an exception. To find out
  where a parse without tags ends, it counts the items instead of characters.
  For example `S = (#'a+'+)+` turns `aaa` into `[:S "aaa" "aa" "a"]`. We compare
  with the set of all parses instead.
- `:optimize :memory` does not terminate if the part of the start rule before the
  repetition, or an item of the repetition that cannot be continued, is
  infinitely ambiguous. We fall back to the ordinary method.
- Printed grammars lack necessary parentheses: `(&'a')*` is printed as `&"a"*`,
  and `<('a' | 'b') 'c'>` as `<"a" | "b" "c">`. They also have superfluous ones:
  `<'a' 'b'>?` is printed as `(<"a" "b">)?`. The test ignores parentheses here,
  but checks that a parser made from *our* printed grammar gives the same parses.
- **Overlooked parses.** Instaparse looks for further parses in rounds, and stops
  after a round that produces only known trees, although a later one might
  produce new ones. For example it finds only one of the two parses of the empty
  text with `S = 'b'? / ('b' 'a' | A?)`, `A = 'a'*`. We continue as long as there
  is unfinished work that can lead to a parse of the whole text (see `live.go`),
  so we have to find every parse that instaparse finds. A parse that only we find
  must be confirmed by the referee.
- Nested negative lookahead at the same position can be evaluated in the wrong
  order, so that the outer one succeeds because the inner one is still
  undecided. The result then depends on the order of unordered alternatives:

      S = !(N 'a') 'a' | !N 'b'        accepts "a", which is wrong
      S = !N 'b' | !(N 'a') 'a'        rejects "a"
      N = !'c'

  The same happens with an ordered choice inside a negative lookahead. These are
  not paradoxical grammars. We wait with a negative lookahead until everything
  that its operand depends on is decided, and reject "a" in both cases (see
  `TestNegationOrder`). The corpus has no such case, but about one in 2000 random
  grammars does. With other corpora the test can therefore report failures that
  are mistakes of instaparse; the referee tells which.
