package web

import (
	"testing"

	"japan/internal/app"
	"japan/internal/data"
)

// TestDictSortsKnownWordsFirst checks the dictionary view groups learned
// words before unlearned ones and flags them with Known so the client can
// draw green tiles. A word counts as learned once every phrase containing it
// is marked known in the progress.
func TestDictSortsKnownWordsFirst(t *testing.T) {
	s, f, p := newTestSession(t)

	// Fresh progress: nothing learned, no word may be flagged known.
	if !s.handleSelect("dict:phrases") {
		t.Fatal("open dictionary failed")
	}
	st := lastState(t, f)
	if st.View != ViewDict || st.Dict == nil {
		t.Fatalf("expected dict view, got %+v", st)
	}
	for _, w := range st.Dict.Words {
		if w.Known {
			t.Fatalf("word %q flagged known without any learned phrases", w.Text)
		}
	}

	// Learn every phrase that contains one chosen dictionary word.
	dict := data.PhraseDictionary()
	if len(dict) == 0 {
		t.Fatal("empty dictionary")
	}
	target := dict[0].Text
	learned := 0
	for phrase := range s.phraseTable {
		words, _ := data.TokenizePhrase(phrase)
		for _, w := range words {
			if w == target {
				p.KnownPhrases = append(p.KnownPhrases, phrase)
				learned++
				break
			}
		}
	}
	if learned == 0 {
		t.Fatalf("word %q appears in no phrase", target)
	}

	if !s.handleSelect("dict:phrases") {
		t.Fatal("reopen dictionary failed")
	}
	st = lastState(t, f)
	words := st.Dict.Words
	found := false
	lastKnown := -1
	firstUnknown := len(words)
	for i, w := range words {
		if w.Text == target {
			found = true
			if !w.Known {
				t.Fatalf("word %q should be known after learning all its phrases", target)
			}
		}
		if w.Known {
			lastKnown = i
		} else if i < firstUnknown {
			firstUnknown = i
		}
	}
	if !found {
		t.Fatalf("target word %q missing from dictionary render", target)
	}
	if lastKnown >= firstUnknown {
		t.Fatalf("known words must come first: last known at %d, first unknown at %d", lastKnown, firstUnknown)
	}
}

// TestDictKnownWordRequiresAllPhrases makes sure a word is not marked learned
// while some phrase containing it remains unknown.
func TestDictKnownWordRequiresAllPhrases(t *testing.T) {
	s, _, p := newTestSession(t)

	// Find a word that occurs in at least two phrases.
	counts := map[string]int{}
	for phrase := range s.phraseTable {
		words, _ := data.TokenizePhrase(phrase)
		seen := map[string]bool{}
		for _, w := range words {
			if !seen[w] {
				counts[w]++
				seen[w] = true
			}
		}
	}
	word, want := "", 0
	for w, n := range counts {
		if n >= 2 {
			word, want = w, n
			break
		}
	}
	if word == "" {
		t.Skip("no word occurs in two or more phrases")
	}

	done := 0
	for phrase := range s.phraseTable {
		words, _ := data.TokenizePhrase(phrase)
		hit := false
		for _, w := range words {
			if w == word {
				hit = true
				break
			}
		}
		if hit && done < want-1 {
			p.KnownPhrases = append(p.KnownPhrases, phrase)
			done++
		}
	}
	if !s.wordIsKnown(word, s.knownSet(s.phraseTable, p.KnownPhrases)) {
		// Partially learned: still unknown. Sanity-check the negative case.
		return
	}
	t.Fatalf("word %q marked known though only %d of %d phrases are learned", word, done, want)
}

var _ = app.ProgressData{}
