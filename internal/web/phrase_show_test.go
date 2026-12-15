package web

import (
	"os"
	"testing"

	"japan/internal/app"
)

// TestMain points the user config directory at a temporary location so the
// session tests never read or overwrite the real progress file in
// ~/.config/japan — stale saved progress there previously made tests fail
// with "same phrase shown" errors unrelated to the code under test.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "japan-web-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type fakeConn struct {
	sent []wsMessage
}

func (f *fakeConn) read() (wsMessage, bool) { return wsMessage{}, false }
func (f *fakeConn) send(m wsMessage) error  { f.sent = append(f.sent, m); return nil }
func (f *fakeConn) closeWrite() error       { return nil }

// newTestSession returns a session whose progress is backed by an in-memory
// store instead of the user's config file, so tests are deterministic and
// never touch real saved progress.
func newTestSession(t *testing.T) (*Session, *fakeConn, *app.ProgressData) {
	t.Helper()
	f := &fakeConn{}
	s := NewSession(f, nil, "")
	p := &app.ProgressData{}
	s.app.LoadProgress = func() app.ProgressData { return *p }
	s.app.SaveProgress = func(d app.ProgressData) error { *p = d; return nil }
	return s, f, p
}

func lastQuiz(t *testing.T, f *fakeConn) *Quiz {
	t.Helper()
	// Skip over non-quiz frames (e.g. the "all done" screen): return the most
	// recent sent state that actually carries a quiz card.
	for i := len(f.sent) - 1; i >= 0; i-- {
		m := f.sent[i]
		if m.State != nil && m.State.Quiz != nil {
			return m.State.Quiz
		}
	}
	t.Fatalf("no quiz state in any frame: %+v", f.sent)
	return nil
}

// lastState returns the most recently sent state.
func lastState(t *testing.T, f *fakeConn) *State {
	t.Helper()
	m := f.sent[len(f.sent)-1]
	if m.State == nil {
		t.Fatalf("no state in last frame: %+v", m)
	}
	return m.State
}

func TestPhraseShowKeepsButtonsAndMovesOnNext(t *testing.T) {
	s, f, _ := newTestSession(t)

	if !s.handleSelect(app.DestPhrases) {
		t.Fatal("start phrases failed")
	}
	first := lastQuiz(t, f)
	if first.Kind != "phrase" || !first.Input || first.Translation != "" {
		t.Fatalf("initial phrase state wrong: %+v", first)
	}
	firstPrompt := first.Prompt

	// "show" reveals the translation but keeps the SAME phrase with buttons.
	if !s.handleAnswer("show") {
		t.Fatal("show action failed")
	}
	q := lastQuiz(t, f)
	if q.Prompt != firstPrompt {
		t.Fatalf("phrase changed after show: %q -> %q", firstPrompt, q.Prompt)
	}
	if q.Translation == "" {
		t.Fatal("translation not revealed")
	}
	if !q.Input {
		t.Fatal("action buttons must stay visible after showing translation")
	}

	// Then the user can still decide on this same phrase and moves to the next.
	if !s.handleAnswer("know") {
		t.Fatal("know action failed")
	}
	q2 := lastQuiz(t, f)
	if q2.Prompt == firstPrompt {
		t.Fatal("expected to move to the next phrase after deciding")
	}
	if q2.Kind != "phrase" || !q2.Input {
		t.Fatalf("next phrase state wrong: %+v", q2)
	}
}

// TestPhraseUnknownShowsDifferentPhrase guards the reported bug: pressing
// "Не могу перевести" must never leave the very same phrase on screen — the
// rotation has to advance to a different one.
func TestPhraseUnknownShowsDifferentPhrase(t *testing.T) {
	s, f, _ := newTestSession(t)

	if !s.handleSelect(app.DestPhrases) {
		t.Fatal("start phrases failed")
	}
	first := lastQuiz(t, f).Prompt

	if !s.handleAnswer("unknown") {
		t.Fatal("unknown action failed")
	}
	q := lastQuiz(t, f)
	if q.Kind != "phrase" {
		t.Fatalf("expected phrase quiz, got %+v", q)
	}
	if q.Prompt == first {
		t.Fatalf("same phrase shown after \"unknown\": %q", first)
	}
	if !q.Input {
		t.Fatal("action buttons missing on the next phrase")
	}
}

// TestKanaWrongNotAskedImmediately guards the reported issue: after a wrong
// answer in the hiragana/katakana quiz, the very same kana must not be asked
// again as the next question. It stays in the retry pool and returns later in
// the rotation instead.
func TestKanaWrongNotAskedImmediately(t *testing.T) {
	s, f, _ := newTestSession(t)

	if !s.handleSelect(app.DestHiragana) {
		t.Fatal("start hiragana failed")
	}
	first := lastQuiz(t, f).Prompt

	// Answer wrongly (empty input counts as an attempt too, but use a wrong
	// non-empty reading so the kana enters the retry pool).
	if !s.handleAnswer("__wrong__") {
		t.Fatal("wrong answer failed")
	}
	if q := lastQuiz(t, f); q.Correct == nil || *q.Correct {
		t.Fatalf("expected wrong-answer feedback, got %+v", q)
	}
	// Continue to the next question.
	if !s.handleAnswer("") {
		t.Fatal("continue after feedback failed")
	}
	q := lastQuiz(t, f)
	if q.Kind != "kana" {
		t.Fatalf("expected kana quiz, got %+v", q)
	}
	if q.Prompt == first {
		t.Fatalf("same kana asked immediately after a mistake: %q", first)
	}
	if q.Retry {
		t.Fatalf("retry card shown immediately after a mistake: %+v", q)
	}
}

// TestPhraseUnknownRetryNotImmediate extends the "unknown" guard: when the
// user marks several phrases as unknown, the rotation keeps preferring the
// retry pool but still never repeats the phrase just decided about.
func TestPhraseUnknownRetryNotImmediate(t *testing.T) {
	s, f, _ := newTestSession(t)

	if !s.handleSelect(app.DestPhrases) {
		t.Fatal("start phrases failed")
	}
	p1 := lastQuiz(t, f).Prompt
	if !s.handleAnswer("unknown") {
		t.Fatal("unknown #1 failed")
	}
	p2 := lastQuiz(t, f).Prompt
	if p2 == p1 {
		t.Fatalf("same phrase shown after \"unknown\": %q", p1)
	}
	if !s.handleAnswer("unknown") {
		t.Fatal("unknown #2 failed")
	}
	p3 := lastQuiz(t, f).Prompt
	if p3 == p2 {
		t.Fatalf("same phrase shown after \"unknown\": %q", p2)
	}
	// Both missed phrases are in the retry pool; the third card must be one
	// of them eventually, but never the just-shown one immediately.
	if !s.handleAnswer("unknown") {
		t.Fatal("unknown #3 failed")
	}
	p4 := lastQuiz(t, f).Prompt
	if p4 == p3 {
		t.Fatalf("same phrase shown after \"unknown\": %q", p3)
	}
}

// TestKanaNoRetryBadgeAfterRestart guards the reported issue end to end: a
// kana missed in one run must not come back as the "Этот материал был
// сложным" card when the section is started again — leaving the quiz ends
// the rotation, so every fresh start begins with plain new material. After a
// mistake and pressing continue, the next card is always a different element.
func TestKanaNoRetryBadgeAfterRestart(t *testing.T) {
	s, f, _ := newTestSession(t)

	if !s.handleSelect(app.DestHiragana) {
		t.Fatal("start hiragana failed")
	}
	first := lastQuiz(t, f).Prompt
	if !s.handleAnswer("__wrong__") {
		t.Fatal("wrong answer failed")
	}
	// Continue past the error screen: must show a different kana, no badge.
	if !s.handleAnswer("") {
		t.Fatal("continue after feedback failed")
	}
	q := lastQuiz(t, f)
	if q.Prompt == first || q.Retry {
		t.Fatalf("expected a different non-retry kana, got %+v", q)
	}

	// Leave to the menu and start the section again: the previously missed
	// kana must not be flagged as "was difficult" on the very first card.
	if !s.handleSelect(app.DestMainMenu) {
		t.Fatal("back to menu failed")
	}
	if !s.handleSelect(app.DestHiragana) {
		t.Fatal("restart hiragana failed")
	}
	for i := 0; i < 5; i++ {
		if q := lastQuiz(t, f); q.Retry {
			t.Fatalf("retry badge shown on fresh start: %+v", q)
		}
		// Keep answering wrongly; the follow-up card must never repeat the
		// just-missed kana immediately (it may return later in the rotation).
		prev := lastQuiz(t, f).Prompt
		if !s.handleAnswer("__wrong__") {
			t.Fatal("wrong answer failed")
		}
		if !s.handleAnswer("") {
			t.Fatal("continue after feedback failed")
		}
		if q := lastQuiz(t, f); q.Prompt == prev {
			t.Fatalf("same card right after a mistake: %+v", q)
		}
	}
}
