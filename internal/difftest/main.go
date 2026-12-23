// Command difftest generates the cases for comparing this module with the
// original instaparse. It writes one JSON object per grammar to standard
// output; gen.clj adds the answers of the original. See README.md.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
)

// A testCase is a grammar with some texts to parse.
type testCase struct {
	Name    string `json:"name"`
	Grammar string `json:"grammar"`
	// Whitespace is ":standard", ":comma" or the grammar of a whitespace
	// parser. If empty there is no automatic whitespace.
	Whitespace string   `json:"whitespace,omitempty"`
	StringCI   bool     `json:"stringCI,omitempty"`
	Start      string   `json:"start,omitempty"`
	Inputs     []string `json:"inputs"`
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("difftest: ")
	seed := flag.Uint64("seed", 1, "seed for the random grammars")
	count := flag.Int("n", 1000, "number of random grammars")
	keep := flag.Bool("paradoxical", false, "generate only paradoxical grammars instead of excluding them")
	flag.Parse()

	out := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	write := func(c testCase) {
		if err := enc.Encode(c); err != nil {
			log.Fatal(err)
		}
	}
	if !*keep {
		for _, c := range handwritten {
			write(c)
		}
	}
	r := rand.New(rand.NewPCG(*seed, 0))
	skipped := 0
	for n := 0; n < *count; {
		g := randomGrammar(r)
		if g.paradoxical() != *keep {
			skipped++
			continue
		}
		write(testCase{
			Name:    fmt.Sprintf("random-%d-%d", *seed, n),
			Grammar: g.String(),
			Inputs:  g.randomInputs(r),
		})
		n++
	}
	if err := out.Flush(); err != nil {
		log.Fatal(err)
	}
	what := "paradoxical"
	if *keep {
		what = "ordinary"
	}
	log.Printf("%d random grammars; skipped %d %s ones", *count, skipped, what)
}
