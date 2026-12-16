package web

import (
	"testing"

	"japan/internal/data"
)

// grammarOf returns the grammar list of the most recently sent state.
func grammarOf(t *testing.T, f *fakeConn) *GrammarList {
	t.Helper()
	st := lastState(t, f)
	if st.View != ViewGrammar {
		t.Fatalf("view = %q, want %q", st.View, ViewGrammar)
	}
	if st.Grammar == nil {
		t.Fatal("state carries no grammar list")
	}
	return st.Grammar
}

func TestShowGrammarRendersFoldedCards(t *testing.T) {
	s, f, _ := newTestSession(t)
	if !s.showGrammar() {
		t.Fatal("showGrammar failed")
	}
	list := grammarOf(t, f)
	if list.Total != len(list.Topics) || list.Total == 0 {
		t.Fatalf("topics: got total %d, len %d", list.Total, len(list.Topics))
	}
	if list.Read != 0 {
		t.Errorf("fresh progress must show 0 read topics, got %d", list.Read)
	}
	for _, c := range list.Topics {
		if c.Open || c.Read {
			t.Errorf("topic %s must arrive folded and unread", c.ID)
		}
		if c.Title == "" || len(c.Points) == 0 || len(c.Examples) == 0 {
			t.Errorf("topic %s is an empty card: %+v", c.ID, c)
		}
	}
}

func TestGrammarReadMarksTopicAndPersists(t *testing.T) {
	s, f, p := newTestSession(t)
	src := data.GrammarTopics()
	if len(src) == 0 {
		t.Fatal("no grammar topics to test with")
	}
	id := src[0].ID

	if !s.markGrammarRead(id) {
		t.Fatal("markGrammarRead failed")
	}
	list := grammarOf(t, f)
	if list.Read != 1 {
		t.Errorf("read counter = %d, want 1", list.Read)
	}
	opened := 0
	for _, c := range list.Topics {
		if c.ID == id {
			if !c.Open {
				t.Errorf("topic %s must be unfolded after being opened", c.ID)
			}
			if !c.Read {
				t.Errorf("topic %s must be marked read", c.ID)
			}
		} else if c.Open {
			t.Errorf("topic %s must stay folded", c.ID)
		}
		if c.Open {
			opened++
		}
	}
	if opened != 1 {
		t.Fatalf("opened cards = %d, want exactly 1", opened)
	}
	if len(p.ReadTopics) != 1 || p.ReadTopics[0] != id {
		t.Fatalf("progress not persisted: %+v", p.ReadTopics)
	}

	// Opening the same topic again must not duplicate the stored id.
	if !s.markGrammarRead(id) {
		t.Fatal("second markGrammarRead failed")
	}
	if len(p.ReadTopics) != 1 {
		t.Errorf("reopening a read topic duplicated it in progress: %+v", p.ReadTopics)
	}
	// The redraw still unfolds it, and the counter stays at one.
	if got := grammarOf(t, f).Read; got != 1 {
		t.Errorf("read counter after reopen = %d, want 1", got)
	}
}

func TestGrammarReadUnknownIDShowsPlainList(t *testing.T) {
	s, f, p := newTestSession(t)
	if !s.markGrammarRead("no-such-topic") {
		t.Fatal("opening an unknown topic must not fail the session")
	}
	list := grammarOf(t, f)
	for _, c := range list.Topics {
		if c.Open {
			t.Errorf("unknown id unfolded topic %s", c.ID)
		}
	}
	if list.Read != 0 {
		t.Errorf("unknown id changed the read counter: %d", list.Read)
	}
	if len(p.ReadTopics) != 0 {
		t.Errorf("unknown id was persisted as read: %+v", p.ReadTopics)
	}
}

func TestGrammarRestoreRebuildsScreen(t *testing.T) {
	s, _, _ := newTestSession(t)
	st := s.restoreView(grammarPrefix + "phrases")
	if st == nil {
		t.Fatal("the grammar screen must survive a page reload")
	}
	if st.View != ViewGrammar || st.Grammar == nil || len(st.Grammar.Topics) == 0 {
		t.Fatalf("restored state is not a grammar list: %+v", st)
	}
	for _, c := range st.Grammar.Topics {
		if c.Open {
			t.Error("a restored list must come back folded")
		}
	}
}

func TestGrammarExampleTranslationFollowsCatalog(t *testing.T) {
	s, f, _ := newTestSession(t)
	if !s.showGrammar() {
		t.Fatal("showGrammar failed")
	}
	catalog := data.AllPhrases()
	for _, c := range grammarOf(t, f).Topics {
		for _, ex := range c.Examples {
			if ex.Text == "" {
				t.Errorf("topic %s has an example with no text", c.ID)
				continue
			}
			if tr, ok := catalog[ex.Text]; ok && ex.Translation != tr {
				t.Errorf("example %q translation %q must match the catalog %q",
					ex.Text, ex.Translation, tr)
			}
		}
	}
}

func TestGrammarCountLabelPlural(t *testing.T) {
	cases := map[int]string{
		1:  "1 тема о частицах и связках",
		2:  "2 темы о частицах и связках",
		5:  "5 тем о частицах и связках",
		11: "11 тем о частицах и связках",
		21: "21 тема о частицах и связках",
	}
	for n, want := range cases {
		if got := grammarCountLabel(n); got != want {
			t.Errorf("grammarCountLabel(%d) = %q, want %q", n, got, want)
		}
	}
}
