package web

import (
	"fmt"
	"testing"

	"japan/internal/data"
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

// TestFinishedLessonCanBeRetaken checks that opening a lesson whose signs are
// already known asks every one of them again instead of closing immediately.
func TestFinishedLessonCanBeRetaken(t *testing.T) {
	s, f, prog := newTestSession(t)
	levels := data.ScriptLevels(data.Hiragana, false)
	prog.MarkLevelCompleted("hiragana", 1)
	known := make([]string, 0, len(levels[0].Kana))
	for k := range levels[0].Kana {
		known = append(known, k)
	}
	prog.KnownHiragana = known

	if !s.handleSelect("level:hiragana:1") {
		t.Fatal("reopen finished lesson failed")
	}
	st := lastState(t, f)
	if st.View != ViewQuiz || st.Quiz == nil || st.Quiz.Prompt == "" || !st.Quiz.Input {
		t.Fatalf("finished lesson should quiz its signs, got %+v", st)
	}
	if _, ok := levels[0].Kana[st.Quiz.Prompt]; !ok {
		t.Fatalf("question %q is not from the lesson", st.Quiz.Prompt)
	}

	asked := map[string]bool{}
	for i := 0; i < len(levels[0].Kana)+5; i++ {
		q := lastQuiz(t, f)
		if _, ok := levels[0].Kana[q.Prompt]; !ok {
			t.Fatalf("retake asked %q outside the lesson", q.Prompt)
		}
		asked[q.Prompt] = true
		if !s.handleAnswer(s.hiraScr.table[q.Prompt]) {
			t.Fatal("answer failed")
		}
		if !s.handleAnswer("continue") {
			t.Fatal("continue failed")
		}
		st = lastState(t, f)
		if st.View == ViewDone {
			break
		}
	}
	if st.View != ViewDone || st.Done == nil || !st.Done.LevelDone || st.Done.Message != "Урок пройден ещё раз!" {
		t.Fatalf("expected a finished retake, got %+v", st)
	}
	if len(asked) != len(levels[0].Kana) {
		t.Fatalf("retake asked %d signs, lesson has %d", len(asked), len(levels[0].Kana))
	}
	if !s.app.LoadProgress().LevelCompleted("hiragana", 1) {
		t.Fatal("retaking a lesson cleared its completion")
	}
}

// TestReviewLevelIsAQuiz checks that a "тест" lesson asks for readings instead
// of showing the signs. The signs are already known from earlier lessons, so
// the test must still question every one of them, hide the alphabet, and
// unlock the next lesson only after they are all answered correctly.
func TestReviewLevelIsAQuiz(t *testing.T) {
	for _, script := range []string{"hiragana", "katakana"} {
		t.Run(script, func(t *testing.T) {
			s, f, prog := newTestSession(t)
			table := data.Hiragana
			if script == "katakana" {
				table = data.Katakana
			}
			levels := data.ScriptLevels(table, script == "katakana")
			if len(levels) < 4 || !levels[2].Review || levels[2].Label != "3 · тест" {
				t.Fatalf("level 3 is not a test: %+v", levels[2])
			}
			known := map[string]bool{}
			for _, n := range []int{1, 2} {
				prog.MarkLevelCompleted(script, n)
				for k := range levels[n-1].Kana {
					known[k] = true
				}
			}
			list := make([]string, 0, len(known))
			for k := range known {
				list = append(list, k)
			}
			if script == "katakana" {
				prog.KnownKatakana = list
			} else {
				prog.KnownHiragana = list
			}

			if !s.handleSelect("levels:" + script) {
				t.Fatal("open levels failed")
			}
			st := lastState(t, f)
			cards := st.Levels.Levels
			if cards[2].Label != "3 · тест" || !cards[2].Review || cards[2].Done || cards[2].Locked {
				t.Fatalf("test card wrong: %+v", cards[2])
			}
			if cards[2].Known != 0 {
				t.Fatalf("untaken test counted signs learned earlier: %d/%d", cards[2].Known, cards[2].Total)
			}
			if !cards[3].Locked {
				t.Fatalf("lesson after the test must stay locked: %+v", cards[3])
			}

			if !s.handleSelect("level:" + script + ":3") {
				t.Fatal("start test failed")
			}
			st = lastState(t, f)
			if st.View != ViewQuiz || st.Quiz == nil || st.Quiz.Prompt == "" || !st.Quiz.Input {
				t.Fatalf("expected a quiz, got %+v", st)
			}
			if st.View == ViewStudy || st.Study != nil {
				t.Fatal("a test must not show study cards")
			}
			if len(st.Quiz.Table) != 0 {
				t.Fatal("a test must not show the alphabet with readings")
			}
			if _, ok := levels[2].Kana[st.Quiz.Prompt]; !ok {
				t.Fatalf("question %q is not part of the test", st.Quiz.Prompt)
			}

			sc := &s.hiraScr
			if script == "katakana" {
				sc = &s.kataScr
			}
			seen := map[string]bool{}
			for i := 0; i < len(levels[2].Kana)+5; i++ {
				q := lastQuiz(t, f)
				if q.Translation != "" {
					t.Fatalf("reading shown before the answer: %+v", q)
				}
				seen[q.Prompt] = true
				if !s.handleAnswer(sc.table[q.Prompt]) {
					t.Fatal("answer failed")
				}
				if st = lastState(t, f); st.Quiz == nil || st.Quiz.Correct == nil || !*st.Quiz.Correct {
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
			if st.View != ViewDone || st.Done == nil || !st.Done.LevelDone || st.Done.Message != "Тест пройден!" {
				t.Fatalf("expected passed test, got %+v", st)
			}
			if len(seen) != len(levels[2].Kana) {
				t.Fatalf("test asked %d signs, level has %d", len(seen), len(levels[2].Kana))
			}
			saved := s.app.LoadProgress()
			if !saved.LevelCompleted(script, 3) {
				t.Fatal("passing the test did not mark the level complete")
			}

			if !s.handleSelect("levels:" + script) {
				t.Fatal("reopen levels failed")
			}
			st = lastState(t, f)
			if !st.Levels.Levels[2].Done || st.Levels.Levels[3].Locked {
				t.Fatalf("test should be done and the next lesson open: %+v", st.Levels.Levels[2:4])
			}
			if st.Levels.Levels[2].Known != st.Levels.Levels[2].Total {
				t.Fatalf("passed test progress: %+v", st.Levels.Levels[2])
			}
			// A later test repeats these signs. Passing them here must not
			// fill that test: it has not been taken, so its progress stays empty
			// and opening it still asks every sign.
			laterIdx := -1
			for i := range levels {
				if i <= 2 || !levels[i].Review {
					continue
				}
				for k := range levels[2].Kana {
					if _, ok := levels[i].Kana[k]; ok {
						laterIdx = i
						break
					}
				}
				if laterIdx >= 0 {
					break
				}
			}
			if laterIdx < 0 {
				t.Fatal("expected a later test that repeats these signs")
			}
			later := st.Levels.Levels[laterIdx]
			if later.Known != 0 || later.Done {
				t.Fatalf("later test counted signs from an earlier test: %+v", later)
			}

			// Opening that later test still asks every sign, including the ones
			// already answered in the test above.
			for n := 1; n <= laterIdx; n++ {
				prog.MarkLevelCompleted(script, n)
				for k := range levels[n-1].Kana {
					known[k] = true
				}
			}
			allKnown := make([]string, 0, len(known))
			for k := range known {
				allKnown = append(allKnown, k)
			}
			if script == "katakana" {
				prog.KnownKatakana = allKnown
			} else {
				prog.KnownHiragana = allKnown
			}
			if !s.handleSelect(fmt.Sprintf("level:%s:%d", script, laterIdx+1)) {
				t.Fatal("start later test failed")
			}
			st = lastState(t, f)
			if st.View != ViewQuiz || st.Quiz == nil {
				t.Fatalf("later test should ask signs, got %+v", st)
			}
			asked := map[string]bool{}
			for i := 0; i < len(levels[laterIdx].Kana)+5; i++ {
				q := lastQuiz(t, f)
				asked[q.Prompt] = true
				if !s.handleAnswer(sc.table[q.Prompt]) {
					t.Fatal("answer failed")
				}
				if !s.handleAnswer("continue") {
					t.Fatal("continue failed")
				}
				st = lastState(t, f)
				if st.View == ViewDone {
					break
				}
			}
			if st.View != ViewDone || st.Done == nil || !st.Done.LevelDone {
				t.Fatalf("expected the later test to finish only after every sign, got %+v", st)
			}
			if len(asked) != len(levels[laterIdx].Kana) {
				t.Fatalf("later test asked %d signs, has %d", len(asked), len(levels[laterIdx].Kana))
			}
			shared := false
			for k := range levels[2].Kana {
				if asked[k] {
					shared = true
					break
				}
			}
			if !shared {
				t.Fatal("later test skipped signs already passed in an earlier test")
			}
		})
	}
}

// TestKatakanaNReopensWaLesson checks that a learner who already finished
// the old ワ lesson still has to learn ン there, and that the closing test
// stays locked until that sign is known.
func TestKatakanaNReopensWaLesson(t *testing.T) {
	s, f, prog := newTestSession(t)
	levels := data.ScriptLevels(data.Katakana, true)
	var known []string
	for k := range data.Katakana {
		if k == "ン" {
			continue
		}
		known = append(known, k)
	}
	prog.KnownKatakana = known
	for n := 1; n <= 18 && n <= len(levels); n++ {
		prog.MarkLevelCompleted("katakana", n)
	}

	if !s.handleSelect("levels:katakana") {
		t.Fatal("open katakana levels failed")
	}
	st := lastState(t, f)
	cards := st.Levels.Levels
	var wa *LevelCard
	for i := range cards {
		if cards[i].Label == "17 · ワヲン" {
			wa = &cards[i]
		}
		if cards[i].Total == 1 && !cards[i].Review {
			t.Fatalf("a one-sign lesson is still on the map: %+v", cards[i])
		}
	}
	if wa == nil {
		t.Fatal("katakana map has no 17 · ワヲン lesson")
	}
	if wa.Done || wa.Locked || wa.Known != 2 || wa.Total != 3 {
		t.Fatalf("ワヲン lesson should be open with ン still to learn: %+v", *wa)
	}
	last := cards[len(cards)-1]
	if !last.Review || !last.Locked || last.Done {
		t.Fatalf("closing test should stay locked until ン is learned: %+v", last)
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
