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

// TestCuteTokenization pins the cute-form segmentation: くて is not a word, so
// the tokenizer must consume おおきくて as one generated token (never the bare
// く of «туфли»), cover everything after it, and give the token a gloss in the
// dictionary.
func TestCuteTokenization(t *testing.T) {
	words, uncovered := TokenizePhrase("みせはおおきくておいしいです。")
	if uncovered != "" {
		t.Fatalf("tokenization left %q uncovered", uncovered)
	}
	want := []string{"みせ", "は", "おおきくて", "おいしい", "です"}
	if strings.Join(words, "|") != strings.Join(want, "|") {
		t.Errorf("TokenizePhrase = %v, want %v", words, want)
	}
	for _, w := range words {
		if w == "く" {
			t.Error("the bare く must never be produced: it would strand て afterward")
		}
	}
	if hasText(phraseVocab, "く") || hasText(phraseVocab, "おおきくて") {
		t.Error("the cute form and the bare く must stay out of the static phraseVocab")
	}
	found := false
	for _, e := range vocabLongestFirst() {
		if e.Text == "おおきくて" {
			found = true
			if e.Translation == "" {
				t.Error("generated cute token must carry the cuteGloss translation")
			}
		}
	}
	if !found {
		t.Error("vocabLongestFirst must expand AdjectiveStems into their くて form")
	}
	for _, e := range PhraseDictionary() {
		if e.Text == "おおきくて" && e.Translation == "" {
			t.Error("dictionary entry おおきくて has no translation")
		}
	}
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
