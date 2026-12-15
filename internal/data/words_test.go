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

func TestPhraseNotesCarryWordNotes(t *testing.T) {
	note := WordNotes["\u3044\u305f\u3060\u304d\u307e\u3059"]
	if note == "" {
		t.Fatal("the dictionary word itadakimasu must have a note")
	}
	for _, phrase := range []string{"\u3044\u305f\u3060\u304d\u307e\u3059", "\u3044\u305f\u3060\u304d\u307e\u3059\u3002"} {
		found := false
		for _, n := range PhraseNotes(phrase) {
			if n == note {
				found = true
			}
		}
		if !found {
			t.Errorf("PhraseNotes(%q) = %v, want the note of the word", phrase, PhraseNotes(phrase))
		}
	}
}
