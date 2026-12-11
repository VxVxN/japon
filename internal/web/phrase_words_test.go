package web

import (
	"testing"

	"japan/internal/data"
)

// learnOnePhrase drives the trainer to a phrase whose tokenization contains the
// wanted word and answers "know" for it, leaving every other phrase unknown.
// It returns the session, the frame log and the progress store.
func learnOnePhrase(t *testing.T, word string) (*Session, *fakeConn) {
	t.Helper()
	s, f, _ := newTestSession(t)
	if !s.handleSelect(data.DestPhrasesForTest) {
		t.Fatal("open phrases failed")
	}
	return s, f
}

// TestLearnPhraseMarksWords: marking a phrase as learned in the trainer must
// also mark the words of that phrase as learned, provided no other phrase of
// the catalog still needs them.
func TestLearnPhraseMarksWords(t *testing.T) {
	s, f, p := newTestSession(t)

	// Pick a phrase whose every word occurs in no other phrase of the catalog.
	phrase, words := singleUsePhrase(t, s)
	for _, w := range words {
		if s.wordIsKnown(w, s.knownSet(s.phraseTable, nil)) {
			t.Fatalf("word %q already known without learned phrases", w)
		}
	}

	if !s.handleSelect(phraseSection) {
		t.Fatal("open phrase section failed")
	}
	if !s.handleSelect(drillPrefix + "phrases") {
		t.Fatal("start phrase trainer failed")
	}

	// Walk the rotation until the chosen phrase is on screen, answering
	// "unknown" for everything else so only it becomes learned.
	learned := false
	for i := 0; i < len(s.phraseTable)+1; i++ {
		q := lastQuiz(t, f)
		if q.Prompt == phrase {
			if !s.handleAnswer("know") {
				t.Fatal("answer know failed")
			}
			learned = true
			break
		}
		if !s.handleAnswer("unknown") {
			t.Fatal("answer unknown failed")
		}
	}
	if !learned {
		t.Fatalf("phrase %q was never offered by the rotation", phrase)
	}

	stored := map[string]bool{}
	for _, w := range p.KnownWords {
		stored[w] = true
	}
	for _, w := range words {
		if !stored[w] {
			t.Fatalf("word %q of the learned phrase %q not marked known: %v", w, phrase, p.KnownWords)
		}
	}

	// The dictionary view reflects the marks right away.
	if !s.handleSelect(dictPrefix + "phrases") {
		t.Fatal("open dictionary failed")
	}
	st := lastState(t, f)
	if st.Dict == nil {
		t.Fatal("dictionary not rendered")
	}
	for _, w := range st.Dict.Words {
		want := false
		for _, x := range words {
			if x == w.Text {
				want = true
			}
		}
		if w.Known != want {
			t.Fatalf("word %q known = %v, want %v", w.Text, w.Known, want)
		}
	}
}

// TestLearnPhraseWordWaitsForOtherPhrases makes sure a word shared with an
// unlearned phrase is not marked when only one of its phrases is learned.
func TestLearnPhraseWordWaitsForOtherPhrases(t *testing.T) {
	s, f, p := newTestSession(t)

	shared, first, rest := sharedWordPhrases(t, s)
	if !s.handleSelect(phraseSection) || !s.handleSelect(drillPrefix + "phrases") {
		t.Fatal("start phrase trainer failed")
	}
	if !offerAndKnow(t, s, f, first) {
		t.Fatalf("phrase %q was never offered", first)
	}
	for _, w := range p.KnownWords {
		if w == shared {
			t.Fatalf("word %q marked known while %d other phrases are unlearned", shared, len(rest)-1)
		}
	}
}

// TestResetPhrasesClearsWords checks the phrase reset drops the derived word
// marks together with the phrases they came from.
func TestResetPhrasesClearsWords(t *testing.T) {
	s, f, p := newTestSession(t)
	phrase, words := singleUsePhrase(t, s)
	p.KnownPhrases = []string{phrase}
	s.recomputeKnownWords(p)
	if err := s.app.SaveProgress(*p); err != nil {
		t.Fatal(err)
	}
	if len(p.KnownWords) == 0 {
		t.Fatalf("no word marked for %q (%v)", phrase, words)
	}

	if !s.handleSelect(appDestMainMenuForTest) {
		t.Fatal("main menu failed")
	}
	if !s.handleSelect(resetPhrasesForTest) {
		t.Fatal("phrase reset prompt failed")
	}
	if !s.handleConfirm(true) {
		t.Fatal("confirm reset failed")
	}
	if len(p.KnownPhrases) != 0 || len(p.KnownWords) != 0 {
		t.Fatalf("reset left progress: phrases=%v words=%v", p.KnownPhrases, p.KnownWords)
	}
}

// singleUsePhrase returns a catalog phrase all of whose words appear in no
// other phrase, together with those words.
func singleUsePhrase(t *testing.T, s *Session) (string, []string) {
	t.Helper()
	counts := map[string]int{}
	for phrase := range s.phraseTable {
		for _, w := range data.PhraseWords(phrase) {
			counts[w]++
		}
	}
	for phrase := range s.phraseTable {
		words := data.PhraseWords(phrase)
		if len(words) == 0 {
			continue
		}
		unique := true
		for _, w := range words {
			if counts[w] != 1 {
				unique = false
				break
			}
		}
		if unique {
			return phrase, words
		}
	}
	t.Fatal("catalog has no phrase made of single-use words")
	return "", nil
}

// sharedWordPhrases returns a word occurring in several phrases, one of them
// and the full list of phrases containing it.
func sharedWordPhrases(t *testing.T, s *Session) (word, first string, all []string) {
	t.Helper()
	hits := map[string][]string{}
	for phrase := range s.phraseTable {
		for _, w := range data.PhraseWords(phrase) {
			found := false
			for _, ph := range hits[w] {
				if ph == phrase {
					found = true
					break
				}
			}
			if !found {
				hits[w] = append(hits[w], phrase)
			}
		}
	}
	for w, list := range hits {
		if len(list) >= 2 {
			return w, list[0], list
		}
	}
	t.Skip("no word occurs in two phrases")
	return "", "", nil
}

// offerAndKnow advances the rotation until the wanted phrase is shown and
// marks it learned; ok is false if the flow ended before reaching it.
func offerAndKnow(t *testing.T, s *Session, f *fakeConn, want string) bool {
	t.Helper()
	for i := 0; i < len(s.phraseTable)+1; i++ {
		m := f.sent[len(f.sent)-1]
		if m.State == nil || m.State.Quiz == nil {
			return false
		}
		if m.State.Quiz.Prompt == want {
			return s.handleAnswer("know")
		}
		if !s.handleAnswer("unknown") {
			return false
		}
	}
	return false
}
