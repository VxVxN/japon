package web

import (
	"testing"
)

// TestLevelsViewFlow walks the full level course over the websocket protocol:
// main menu -> "levels:hiragana" picker -> "level:hiragana:1" study phase ->
// quiz navigation -> answering every kana correctly -> the level-done screen.
// It guards the client/server contract the web frontend relies on.
func TestLevelsViewFlow(t *testing.T) {
	s, f, _ := newTestSession(t)

	// The level map opens via the "levels:<script>" select action.
	if !s.handleSelect("levels:hiragana") {
		t.Fatal("open levels failed")
	}
	st := lastState(t, f)
	if st.View != ViewLevels || st.Levels == nil || st.Levels.Section != "hiragana" {
		t.Fatalf("expected levels view, got %+v", st)
	}
	cards := st.Levels.Levels
	if len(cards) == 0 {
		t.Fatal("empty level list")
	}
	if cards[0].Locked || !cards[0].Done && cards[0].Known > 0 {
		t.Fatalf("first level wrong: %+v", cards[0])
	}
	if len(cards) > 1 && !cards[1].Locked {
		t.Fatalf("second level must be locked at the start: %+v", cards[1])
	}

	// Starting a level enters the study phase with its first card.
	if !s.handleSelect("level:hiragana:1") {
		t.Fatal("start level failed")
	}
	st = lastState(t, f)
	if st.View != ViewStudy || st.Study == nil || st.Study.Level != 1 {
		t.Fatalf("expected study view, got %+v", st)
	}
	if st.Study.Index != 0 || len(st.Study.Cards) == 0 {
		t.Fatalf("study deck wrong: %+v", st.Study)
	}
	nCards := len(st.Study.Cards)

	// Browse forward through the whole deck; the last "next" starts the quiz.
	for i := 0; i < nCards-1; i++ {
		if !s.handleAnswer("next") {
			t.Fatal("study next failed")
		}
		st = lastState(t, f)
		if st.View != ViewStudy || st.Study.Index != i+1 {
			t.Fatalf("study index after %d nexts: %+v", i+1, st.Study)
		}
	}
	if !s.handleAnswer("prev") {
		t.Fatal("study prev failed")
	}
	if st = lastState(t, f); st.View != ViewStudy || st.Study.Index != nCards-2 {
		t.Fatalf("study prev wrong: %+v", st.Study)
	}
	if !s.handleAnswer("quiz") {
		t.Fatal("skip to quiz failed")
	}
	q := lastQuiz(t, f)
	if q.Kind != "kana" || q.Prompt == "" {
		t.Fatalf("expected level quiz question, got %+v", q)
	}

	// Answer every pending kana correctly: feedback -> continue -> next.
	sc := &s.hiraScr
	for i := 0; i < nCards+5; i++ {
		prompt := lastQuiz(t, f).Prompt
		if !s.handleAnswer(sc.table[prompt]) {
			t.Fatal("answer failed")
		}
		if st = lastState(t, f); st.View != ViewQuiz || st.Quiz.Correct == nil || !*st.Quiz.Correct {
			t.Fatalf("expected correct feedback, got %+v", st.Quiz)
		}
		if !s.handleAnswer("continue") {
			t.Fatal("continue failed")
		}
		st = lastState(t, f)
		if st.View == ViewDone {
			break
		}
	}
	st = lastState(t, f)
	if st.View != ViewDone || st.Done == nil || !st.Done.LevelDone {
		t.Fatalf("expected completed level screen, got %+v", st)
	}
	if st.Done.Section != "hiragana" || st.Done.Level != 1 || !st.Done.NextOpen {
		t.Fatalf("done info wrong: %+v", st.Done)
	}

	// The picker now reports level 1 done and level 2 unlocked.
	if !s.handleSelect("levels:hiragana") {
		t.Fatal("reopen levels failed")
	}
	st = lastState(t, f)
	if st.View != ViewLevels || !st.Levels.Levels[0].Done || st.Levels.Levels[1].Locked {
		t.Fatalf("level unlock state wrong: %+v", st.Levels.Levels[:2])
	}
}

// TestStudyActionNotConsumedAsAnswer makes sure a stray control value never
// leaks into the plain kana quiz (awaitAnswer ignores non-romaji anyway, but
// the routing must only fire while awaiting the study phase).
func TestStudyActionRouting(t *testing.T) {
	s, f, _ := newTestSession(t)
	if !s.handleSelect("levels:katakana") {
		t.Fatal("open katakana levels failed")
	}
	if st := lastState(t, f); st.View != ViewLevels || st.Levels.Section != "katakana" {
		t.Fatalf("expected katakana levels, got %+v", st)
	}
	if !s.handleSelect("level:katakana:1") {
		t.Fatal("start katakana level failed")
	}
	st := lastState(t, f)
	if st.View != ViewStudy || st.Study.Section != "katakana" {
		t.Fatalf("expected katakana study view, got %+v", st)
	}
	// Leaving back to the level list from the study phase.
	if !s.handleAnswer("levels") {
		t.Fatal("back to levels failed")
	}
	if st = lastState(t, f); st.View != ViewLevels {
		t.Fatalf("expected levels view after leaving study, got %q", st.View)
	}
}
