package web

import (
	"testing"

	"japan/internal/data"
)

// TestDrillWorksAfterScriptLearned checks the trainer keeps working even when
// every kana of a script is already known: instead of dead-ending on an
// "already learned" screen, it starts a repeat run over all signs.
func TestDrillWorksAfterScriptLearned(t *testing.T) {
	s, f, p := newTestSession(t)

	// Pretend the whole hiragana table was learned in earlier sessions.
	for k := range data.Hiragana {
		p.KnownHiragana = append(p.KnownHiragana, k)
	}

	if !s.handleSelect("drill:hiragana") {
		t.Fatal("start trainer failed")
	}
	st := lastState(t, f)
	if st.View != ViewQuiz || st.Quiz == nil {
		t.Fatalf("trainer must ask a question after full learning, got view %q", st.View)
	}
	q := st.Quiz
	if q.Kind != "kana" || q.Prompt == "" || data.Hiragana[q.Prompt] == "" {
		t.Fatalf("repeat trainer did not ask a hiragana sign: %+v", q)
	}
	if q.Hint == "" {
		t.Fatalf("repeat trainer hint is empty: %+v", q)
	}

	// Answer correctly: the rotation continues with another sign instead of
	// jumping to the stats screen the moment "nothing unknown" is detected.
	seen := map[string]bool{q.Prompt: true}
	first := q.Prompt
	s.handleAnswer(data.Hiragana[first]) // feedback
	s.handleAnswer("")                   // continue
	q2 := lastState(t, f)
	if q2.View != ViewQuiz || q2.Quiz == nil {
		t.Fatalf("repeat trainer must continue asking, got view %q", q2.View)
	}
	if q2.Quiz.Prompt == first {
		t.Fatalf("same card right after answering: %s", first)
	}
	seen[q2.Quiz.Prompt] = true

	// Walk the whole deck: every answer is correct and every sign belongs to
	// the table; the run keeps going until the rotation ends.
	for i := 0; i < len(data.Hiragana); i++ {
		cur := lastState(t, f)
		if cur.View != ViewQuiz || cur.Quiz == nil {
			break // the rotation ended before the cap: fine
		}
		k := cur.Quiz.Prompt
		if data.Hiragana[k] == "" {
			t.Fatalf("step %d: repeat run asked a non-hiragana sign %q", i, k)
		}
		seen[k] = true
		s.handleAnswer(data.Hiragana[k])
		s.handleAnswer("")
	}
	end := lastState(t, f)
	if end.View != ViewQuiz || end.Quiz == nil {
		t.Fatalf("expected the repeat run to still be asking, got view %q", end.View)
	}
	if len(seen) < len(data.Hiragana)/2 {
		t.Fatalf("repeat run only visited %d of %d signs", len(seen), len(data.Hiragana))
	}
}

// TestDrillStillSkipsKnownKana checks the ordinary (partially learned) trainer
// behaviour is unchanged: only unknown signs are asked, and the run ends with
// the stats screen as soon as nothing unknown is left.
func TestDrillStillSkipsKnownKana(t *testing.T) {
	s, f, p := newTestSession(t)

	var unknown []string
	for k := range data.Hiragana {
		unknown = append(unknown, k)
	}
	if len(unknown) < 3 {
		t.Fatalf("need at least 3 unknown kana, got %d", len(unknown))
	}
	// Learn all but two signs.
	for _, k := range unknown[:len(unknown)-2] {
		p.KnownHiragana = append(p.KnownHiragana, k)
	}
	left := map[string]bool{unknown[len(unknown)-2]: true, unknown[len(unknown)-1]: true}

	if !s.handleSelect("drill:hiragana") {
		t.Fatal("start trainer failed")
	}
	for i := 0; i < 2; i++ {
		q := lastState(t, f)
		if q.View != ViewQuiz || q.Quiz == nil {
			t.Fatalf("step %d: expected quiz, got %+v", i, q)
		}
		k := q.Quiz.Prompt
		if !left[k] {
			t.Fatalf("step %d: known sign %s asked by the normal trainer", i, k)
		}
		delete(left, k)
		s.handleAnswer(data.Hiragana[k])
		s.handleAnswer("")
	}
	end := lastState(t, f)
	if end.View != ViewStats {
		t.Fatalf("normal trainer must end with stats once all unknown are answered, got %q", end.View)
	}
}

// TestDrillRepeatRunsManyQuestions verifies the trainer over a fully learned
// script keeps asking many questions in a row (new cycles start when the
// deck runs out) instead of ending after one sign.
func TestDrillRepeatRunsManyQuestions(t *testing.T) {
s, f, p := newTestSession(t)
for k := range data.Hiragana {
p.KnownHiragana = append(p.KnownHiragana, k)
}
if !s.handleSelect("drill:hiragana") {
t.Fatal("start trainer failed")
}
prev := ""
asked := 0
for i := 0; i < 3*len(data.Hiragana); i++ {
st := lastState(t, f)
if st.View != ViewQuiz || st.Quiz == nil || !st.Quiz.Input {
t.Fatalf("question %d: expected an active quiz card, got view %q", asked, st.View)
}
k := st.Quiz.Prompt
if data.Hiragana[k] == "" {
t.Fatalf("question %d: bad prompt %q", asked, k)
}
if k == prev {
t.Fatalf("same prompt twice in a row: %s", k)
}
prev = k
asked++
if i%5 == 0 {
s.handleAnswer("не-то") // wrong sometimes -> retry pool
} else {
s.handleAnswer(data.Hiragana[k])
}
s.handleAnswer("")
}
if asked != 3*len(data.Hiragana) {
t.Fatalf("asked %d", asked)
}
}
