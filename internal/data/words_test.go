package data

import (
	"strings"
	"testing"
)

func TestPhraseDictionaryCoversEveryPhrase(t *testing.T) {
	used := map[string]int{}
	for phrase := range AllPhrases() {
		words, rest := TokenizePhrase(phrase)
		if rest != "" {
			t.Errorf("%q left uncovered text %q", phrase, rest)
		}
		if strings.Join(words, "") != stripPhraseBreaks(phrase) {
			t.Errorf("%q tokenized to %q", phrase, words)
		}
		for _, w := range words {
			used[w]++
		}
	}

	seen := map[string]bool{}
	for _, e := range PhraseDictionary() {
		if e.Text == "" || e.Translation == "" {
			t.Errorf("incomplete dictionary entry %+v", e)
		}
		if seen[e.Text] {
			t.Errorf("duplicate dictionary word %s", e.Text)
		}
		seen[e.Text] = true
		if used[e.Text] == 0 {
			t.Errorf("dictionary word %s does not occur in any phrase", e.Text)
		}
	}
	if len(seen) != len(used) {
		t.Fatalf("dictionary has %d words, phrases contain %d", len(seen), len(used))
	}
	for _, e := range phraseVocab {
		if used[e.Text] == 0 {
			t.Errorf("lexicon word %s never occurs in a phrase", e.Text)
		}
	}
}

func stripPhraseBreaks(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !isPhraseBreak(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
