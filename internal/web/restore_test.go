package web

import (
	"testing"

	"japan/internal/app"
)

// A reloading browser tab reconnects with the same tab id and sends a
// "restore" handshake carrying the destination it was on. The session must
// resume that screen instead of dropping the user to the main menu.

// newTestSessionWithHub is newTestSession bound to a shared hub so several
// fake connections can stand in for reloads of the same browser tab.
func newTestSessionWithHub(t *testing.T, h *hub, tab string) (*Session, *fakeConn, *app.ProgressData) {
	t.Helper()
	f := &fakeConn{}
	s := NewSession(f, h, tab)
	p := &app.ProgressData{}
	s.app.LoadProgress = func() app.ProgressData { return *p }
	s.app.SaveProgress = func(d app.ProgressData) error { *p = d; return nil }
	return s, f, p
}

func TestRestoreResumesCachedScreen(t *testing.T) {
	h := newHub()

	// First visit: open the katakana section hub in tab "t1".
	s1, f1, _ := newTestSessionWithHub(t, h, "t1")
	if !s1.handleSelect(sectionPrefix + "katakana") { // -> section hub (menu view)
		t.Fatal("select section:katakana failed")
	}
	st := lastState(t, f1)
	if st.View != ViewMenu || st.Back != app.DestMainMenu {
		t.Fatalf("expected katakana section hub, got view=%q back=%q", st.View, st.Back)
	}

	// Reload: same tab id, restore handshake. Must come back to the section
	// hub, not the main menu.
	s2, f2, _ := newTestSessionWithHub(t, h, "t1")
	if !s2.DeliverAction(wsMessage{Type: "restore", Restore: sectionPrefix + "katakana"}) {
		t.Fatal("restore action rejected")
	}
	got := lastState(t, f2)
	if got.View != ViewMenu || got.Back != app.DestMainMenu {
		t.Fatalf("expected resumed section hub, got view=%q back=%q", got.View, got.Back)
	}
	if len(got.Menu) == 0 || got.Menu[0].ID != tablePrefix+"katakana" {
		t.Fatalf("resumed wrong screen: %+v", got.Menu)
	}
}

func TestRestoreRebuildsWhenCacheMisses(t *testing.T) {
	h := newHub()

	// Visit the phrase list in tab "t2", then let nothing else happen.
	s1, f1, _ := newTestSessionWithHub(t, h, "t2")
	if !s1.handleSelect(listPrefix + "phrases") {
		t.Fatal("open phrase list failed")
	}
	if lastState(t, f1).View != ViewPhraseList {
		t.Fatal("expected phrase list after select")
	}

	// Simulate a server restart: the hub cache is gone, but the client still
	// persists its destination. The restore must rebuild the screen from it.
	fresh := newHub()
	s2, f2, _ := newTestSessionWithHub(t, fresh, "t2")
	if !s2.DeliverAction(wsMessage{Type: "restore", Restore: listPrefix + "phrases"}) {
		t.Fatal("restore action rejected")
	}
	if got := lastState(t, f2); got.View != ViewPhraseList {
		t.Fatalf("expected rebuilt phrase list, got %q", got.View)
	}
}

func TestRestoreUnknownDestinationFallsBackToMenu(t *testing.T) {
	s, f, _ := newTestSessionWithHub(t, newHub(), "t3")
	// Nothing cached and the destination cannot be rebuilt: the restore must
	// still push a state (the main menu), never leave the tab hanging.
	if !s.DeliverAction(wsMessage{Type: "restore", Restore: "level:hiragana:999"}) {
		t.Fatal("restore action rejected")
	}
	if len(f.sent) == 0 {
		t.Fatal("restore sent no state at all")
	}
	got := lastState(t, f)
	if got.View != ViewMenu || got.Back != "" {
		t.Fatalf("expected main menu fallback, got view=%q back=%q", got.View, got.Back)
	}
}

func TestHandshakeTimeoutDoesNotWipeCache(t *testing.T) {
	h := newHub()

	s1, _, _ := newTestSessionWithHub(t, h, "t4")
	if !s1.handleSelect(sectionPrefix + "hiragana") {
		t.Fatal("select section:hiragana failed")
	}

	// A brand-new connection that never restores (Serve's deadline fires and
	// pushes the plain menu) must not overwrite the tab's remembered screen.
	s2, f2, _ := newTestSessionWithHub(t, h, "t4")
	s2.lastDest = "" // no select happened on this connection
	if !s2.sendState(s2.menuState()) {
		t.Fatal("menu send failed")
	}

	// A later restore for the same tab still finds the section hub.
	s3, f3, _ := newTestSessionWithHub(t, h, "t4")
	if !s3.DeliverAction(wsMessage{Type: "restore", Restore: sectionPrefix + "hiragana"}) {
		t.Fatal("restore action rejected")
	}
	got := lastState(t, f3)
	if got.View != ViewMenu || got.Back != app.DestMainMenu || len(got.Menu) == 0 {
		t.Fatalf("expected resumed hiragana hub, got view=%q back=%q menu=%+v", got.View, got.Back, got.Menu)
	}
	_ = f2
}
