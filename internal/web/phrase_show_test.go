package web

import (
	"testing"

	"test/internal/app"
)

type fakeConn struct {
	sent []wsMessage
}

func (f *fakeConn) read() (wsMessage, bool) { return wsMessage{}, false }
func (f *fakeConn) send(m wsMessage) error  { f.sent = append(f.sent, m); return nil }
func (f *fakeConn) closeWrite() error       { return nil }

func lastQuiz(t *testing.T, f *fakeConn) *Quiz {
	t.Helper()
	m := f.sent[len(f.sent)-1]
	if m.State == nil || m.State.Quiz == nil {
		t.Fatalf("no quiz state in last frame: %+v", m)
	}
	return m.State.Quiz
}

func TestPhraseShowKeepsButtonsAndMovesOnNext(t *testing.T) {
	f := &fakeConn{}
	s := NewSession(f, nil)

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
	f := &fakeConn{}
	s := NewSession(f, nil)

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
f := &fakeConn{}
s := NewSession(f, nil)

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
}

// TestPhraseUnknownRetryNotImmediate extends the "unknown" guard: when the
// user marks several phrases as unknown, the rotation keeps preferring the
// retry pool but still never repeats the phrase just decided about.
func TestPhraseUnknownRetryNotImmediate(t *testing.T) {
f := &fakeConn{}
s := NewSession(f, nil)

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
