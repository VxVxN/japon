package web

import (
	"testing"

	"japan/internal/app"
)

func TestReproBadge(t *testing.T) {
	for run := 0; run < 20; run++ {
		s, f, _ := newTestSession(t)
		s.handleSelect(app.DestHiragana)
		first := lastQuiz(t, f).Prompt
		s.handleAnswer("__wrong__")
		s.handleAnswer("")
		q := lastQuiz(t, f)
		if q.Prompt == first || q.Retry {
			t.Fatalf("run %d: after mistake got %+v", run, q)
		}
		s.handleSelect(app.DestMainMenu)
		s.handleSelect(app.DestHiragana)
		for i := 0; i < 5; i++ {
			q := lastQuiz(t, f)
			if q.Retry {
				t.Fatalf("run %d iter %d: retry badge on fresh start: prompt=%s", run, i, q.Prompt)
			}
			prev := q.Prompt
			s.handleAnswer("__wrong__")
			s.handleAnswer("")
			q2 := lastQuiz(t, f)
			if q2.Prompt == prev {
				t.Fatalf("run %d iter %d: same card after mistake: %s", run, i, prev)
			}
		}
	}
}
