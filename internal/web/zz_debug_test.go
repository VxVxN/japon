package web

import (
"testing"

"japan/internal/data"
)

func TestDebugDrill(t *testing.T) {
s, f, p := newTestSession(t)
for k := range data.Hiragana {
p.KnownHiragana = append(p.KnownHiragana, k)
}
s.handleSelect("drill:hiragana")
st := lastState(t, f)
first := st.Quiz.Prompt
t.Logf("first prompt=%q awaiting=%q", first, s.awaiting)
s.handleAnswer(data.Hiragana[first])
t.Logf("after correct: awaiting=%q prompt=%q drillRepeat=%v knownInSaved=%d", s.awaiting, s.prompt, s.drillRepeat, len(p.KnownHiragana))
s.handleAnswer("")
t.Logf("after continue: awaiting=%q prompt=%q drillRepeat=%v askedTrack=%d frames=%d", s.awaiting, s.prompt, s.drillRepeat, len(s.askedTrack), len(f.sent))
last := f.sent[len(f.sent)-1]
if last.State != nil {
t.Logf("last view=%q quiz=%v", last.State.View, last.State.Quiz != nil)
}
}
