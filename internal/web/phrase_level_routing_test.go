package web

import (
	"testing"

	"japan/internal/app"
	"japan/internal/data"
)

// TestPhraseLevelChoiceStaysInTheLevel guards the routing of the phrase level
// quiz: while a phrase level runs, every answer on a question card must be
// handled by the level flow. Previously the choice was dispatched purely by the
// prompt prefix, so it landed in the free trainer instead — the next card then
// came from the whole catalog with the trainer hint ("Уже выучено: N из M")
// and the user was thrown out of the lesson into a course-wide test.
func TestPhraseLevelChoiceStaysInTheLevel(t *testing.T) {
	s, f, _ := newTestSession(t)
	levels := data.PhraseLevels()
	if len(levels) < 2 {
		t.Fatal("expected at least two phrase levels")
	}
	l1 := levels[0]
	if l1.Review {
		t.Fatal("level 1 is expected to be a study lesson")
	}
	// Fresh learner: nothing known yet, so the first lesson is open.
	if !s.handleSelect("level:phrases:1") {
		t.Fatal("start phrase level failed")
	}
	st := lastState(t, f)
	if st.View != ViewStudy || st.Study == nil || st.Study.Section != "phrases" {
		t.Fatalf("expected phrase study view, got %+v", st)
	}
	nCards := len(st.Study.Cards)

	// Browse the deck; the last "next" starts the level quiz.
	for i := 0; i < nCards-1; i++ {
		if !s.handleAnswer("next") {
			t.Fatal("study next failed")
		}
	}
	if !s.handleAnswer("quiz") {
		t.Fatal("skip to quiz failed")
	}
	q := lastQuiz(t, f)
	if q.Kind != "phrase" || q.Prompt == "" {
		t.Fatalf("expected a phrase-level question, got %+v", q)
	}
	if _, ok := l1.Phrases[q.Prompt]; !ok {
		t.Fatalf("question %q is not part of level 1", q.Prompt)
	}

	// "Показался знакомым": the phrase is marked learned and the very next
	// card must still belong to the same level, carrying the level hint.
	if !s.handleAnswer("know") {
		t.Fatal("choice know failed")
	}
	st = lastState(t, f)
	if st.Quiz == nil {
		t.Fatalf("expected the level to keep asking, got %+v", st)
	}
	if _, ok := l1.Phrases[st.Quiz.Prompt]; !ok {
		t.Fatalf("after \"могу перевести\" the app left the lesson: next card %q is not from level 1", st.Quiz.Prompt)
	}
	if want := "Уровень 1 · осталось"; len(st.Quiz.Hint) < len(want) || st.Quiz.Hint[:len(want)] != want {
		t.Fatalf("the trainer hint leaked into the level quiz: %q", st.Quiz.Hint)
	}
	saved := s.app.LoadProgress()
	found := false
	for _, k := range saved.KnownPhrases {
		if k == q.Prompt {
			found = true
		}
	}
	if !found {
		t.Fatal("marking the phrase known did not persist it")
	}

	// Answer the rest of the level correctly: the run ends on the level
	// results screen, never on the big-test / trainer completion screen.
	for i := 0; i < len(l1.Phrases)+5; i++ {
		q := lastQuiz(t, f)
		if _, ok := l1.Phrases[q.Prompt]; !ok {
			t.Fatalf("level quiz asked %q outside the level", q.Prompt)
		}
		if !s.handleAnswer("know") {
			t.Fatal("choice know failed")
		}
		st = lastState(t, f)
		if st.View == ViewDone {
			break
		}
	}
	if st.View != ViewDone || st.Done == nil || !st.Done.LevelDone {
		t.Fatalf("expected the completed level screen, got %+v", st)
	}
	if st.Done.Section != "phrases" || st.Done.Level != l1.Number {
		t.Fatalf("done info escaped the level: %+v", st.Done)
	}
	if !s.app.LoadProgress().LevelCompleted("phrases", l1.Number) {
		t.Fatal("finishing the level did not mark it complete")
	}
	// The second level is unlocked now.
	if !s.handleSelect("levels:phrases") {
		t.Fatal("open phrase levels failed")
	}
	st = lastState(t, f)
	if st.View != ViewLevels || st.Levels.Levels[1].Locked {
		t.Fatalf("level 2 should be unlocked after level 1: %+v", st.Levels.Levels[1])
	}
	_ = app.DestMainMenu
}
