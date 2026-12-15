// Package web serves the learning application over HTTP and WebSocket.
// Each browser connection owns a Session: it loads progress, pushes JSON
// view models, and applies the actions the page sends back (select, answer,
// confirm).
package web

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"japan/internal/app"
	"japan/internal/data"
)

// wsMessage is one JSON frame exchanged with the browser.
//
// Server -> client: {"type":"state","state":{...}} | {"type":"closed"}.
// Client -> server: {"type":"action","action":"select|answer|confirm","value":...}.
type wsMessage struct {
	Type   string `json:"type"`
	State  *State `json:"state,omitempty"`
	Action string `json:"action,omitempty"`
	Value  string `json:"value,omitempty"`
	// Restore is the screen a reloading tab persisted (its last select
	// destination). The client sends it twice: as the "restore" action of the
	// first frame after connecting, and again as the value of the follow-up
	// "select restore" — the read loop only forwards actions to the session,
	// so the select path is what actually resumes the screen; the dedicated
	// action type is kept for clarity and future use.
	Restore string          `json:"restore,omitempty"`
	Raw     json.RawMessage `json:"raw,omitempty"` // typed payload (bool for confirm)
	Message string          `json:"message,omitempty"`
}

// conn abstracts the transport used to talk to the browser. The real
// implementation wraps a websocket connection; tests inject a fake one.
type conn interface {
	read() (wsMessage, bool)
	send(m wsMessage) error
	closeWrite() error
}

// hub tracks all live sessions so their goroutines can be released when the
// server shuts down. It also remembers the last screen of every browser tab
// (keyed by the tab id the client keeps in sessionStorage) for a short while,
// so reloading the page resumes that screen instead of the main menu.
type hub struct {
	mu       sync.Mutex
	sessions map[*Session]struct{}
	closed   bool
	resume   map[string]resumeEntry
}

// resumeEntry is one cached screen: the exact view model the tab was shown
// and the select destination that produced it (checked against what the
// reloaded client persisted, so a stale pair never restores the wrong card).
type resumeEntry struct {
	state *State
	dest  string
	at    time.Time
}

// resumeTTL bounds how long a disconnected tab's screen can be restored.
const resumeTTL = 30 * time.Minute

func newHub() *hub {
	return &hub{sessions: map[*Session]struct{}{}, resume: map[string]resumeEntry{}}
}

// remember stores the last screen of a tab for a later reconnect.
func (h *hub) remember(tab, dest string, st *State) {
	if h == nil || tab == "" || st == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.resume == nil {
		h.resume = map[string]resumeEntry{}
	}
	h.resume[tab] = resumeEntry{state: st, dest: dest, at: time.Now()}
	h.evictResumeLocked(time.Now())
}

// cached returns the remembered screen of a tab, if it has not expired.
func (h *hub) cached(tab string) *resumeEntry {
	if h == nil || tab == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	e, ok := h.resume[tab]
	if !ok {
		return nil
	}
	if time.Since(e.at) > resumeTTL {
		delete(h.resume, tab)
		return nil
	}
	return &e
}

func (h *hub) evictResumeLocked(now time.Time) {
	for k, e := range h.resume {
		if now.Sub(e.at) > resumeTTL {
			delete(h.resume, k)
		}
	}
}

// forget drops a tab's remembered screen (used when the client persisted a
// different destination than the cached one).
func (h *hub) forget(tab string) {
	if h == nil || tab == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.resume, tab)
}

func (h *hub) register(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		go s.Close()
		return
	}
	h.sessions[s] = struct{}{}
}

func (h *hub) unregister(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.sessions, s)
}

func (h *hub) closeAll() {
	h.mu.Lock()
	list := make([]*Session, 0, len(h.sessions))
	for s := range h.sessions {
		list = append(list, s)
	}
	h.sessions = map[*Session]struct{}{}
	h.closed = true
	h.mu.Unlock()
	for _, s := range list {
		s.Close()
	}
}

// scriptSpec describes one kana data set tracked by the session.
type scriptSpec struct {
	dest       string // app.DestHiragana / app.DestKatakana
	name       string // display name
	title      string // view title
	table      map[string]string
	knownField func(*app.ProgressData) *[]string
}

// resetTarget is a progress area waiting for a yes/no confirmation.
// script is one of hiragana, katakana, phrases, dialogues.
type resetTarget struct {
	label  string
	script string
}

// Session is one browser tab running the application.
type Session struct {
	c   conn
	hub *hub
	app *app.App

	// lastState is the most recent view model pushed to this tab.
	lastState *State

	// Navigation memory used to resume the screen the tab was on after a page
	// reload. tab is the client's sessionStorage id; lastDest is the select
	// destination that produced lastState; restore carries the destination the
	// client persisted (sent in the first message of a reconnecting tab).
	// lastDest/restore are touched only from DeliverAction (the websocket read
	// loop), like the other action fields.
	tab      string
	lastDest string
	restore  string

	quit      chan struct{}
	closeOnce sync.Once
	mu        sync.Mutex
	closed    bool

	// Interaction state. All fields below are guarded by actMu and only
	// touched from DeliverAction (the websocket read-loop goroutine).
	actMu        sync.Mutex
	awaiting     string // one of awaitNone / awaitAnswer / awaitFeedback / awaitConfirm / awaitStudy
	prompt       string // current question prompt (kana symbol / phrase key)
	pendingReset *resetTarget

	// Level-based course state (see levelsFor / PhraseLevels / startLevel).
	// The same machine drives the kana scripts and the phrase catalog: for
	// phrases levelScr is nil, levelCourse is "phrases" and levelKana holds
	// phrase keys instead of kana.
	levelScr      *scriptSpec     // script of the running kana level course
	levelCourse   string          // course id of a running level ("phrases" when levelScr is nil)
	levelNo       int             // current level number (0 = no level active)
	levelKana     []string        // pending quiz pool of the level (kana or phrase keys)
	levelAll      map[string]bool // every item (kana or phrase) the level covers
	levelDoneFlag bool            // level completion was already persisted
	levelReview   bool            // current level is a test over earlier items
	levelRetake   bool            // finished lesson played again: every item is asked
	drillRepeat   bool            // free trainer run over a fully learned script
	levelPassed   map[string]bool // items answered correctly in the current test or retake
	studyCards    []string        // study-phase card order (kana or phrase keys)
	studyIdx      int             // currently shown study card (0-based)

	hiraScr, kataScr scriptSpec
	// Cached level schedules of both scripts (the tables are static, so the
	// schedule is built once per session).
	hiraLevels, kataLevels []*data.Level
	// Cached level schedule of the phrase course (its catalog is static too).
	phraseLevels []*data.PhraseLevel
	phraseTable  map[string]string
	// askedTracks which keys were already shown during the current quiz run.
	// The rotation prefers not-yet-asked material first and only cycles back
	// to previously shown items once everything else is exhausted; that is
	// what keeps a just-missed sign from returning as the very next card
	// (it was asked, the others were not).
	askedTrack map[string]bool
	// retryPool tracks the kana and phrases answered incorrectly during the
	// current run. A just-missed item must never come back as the very next
	// question: it stays in the pool but is excluded from the immediate
	// re-ask (see askNextKana / askNextPhrase) and returns only after at
	// least one other pending item was shown.
	retryPool map[string]bool
	// lastAsked remembers the most recently shown kana or phrase key. Even
	// when the client re-renders a stale state, the server never sends the
	// same prompt twice in a row, so a missed item cannot pop up again
	// immediately with the "difficult material" badge.
	lastAsked string
}

// NewSession wires an app.App around the given connection. It is separated
// from the HTTP handler so tests can create sessions over a fake transport.
// tab identifies the browser tab (a reload keeps it, a new tab does not) and
// lets the hub restore the tab's last screen after a reconnect.
func NewSession(c conn, h *hub, tab string) *Session {
	s := &Session{
		c:   c,
		hub: h,
		tab: tab,
		quit: make(chan struct{}),
	}

	a := app.New()
	s.app = a

	s.hiraScr = scriptSpec{
		dest:       app.DestHiragana,
		name:       "hiragana",
		title:      "Хирагана",
		table:      data.Hiragana,
		knownField: func(p *app.ProgressData) *[]string { return &p.KnownHiragana },
	}
	s.kataScr = scriptSpec{
		dest:       app.DestKatakana,
		name:       "katakana",
		title:      "Катакана",
		table:      data.Katakana,
		knownField: func(p *app.ProgressData) *[]string { return &p.KnownKatakana },
	}
	s.phraseTable = data.AllPhrases()
	s.retryPool = map[string]bool{}
	s.askedTrack = map[string]bool{}
	s.lastAsked = ""

	if h != nil {
		h.register(s)
	}
	return s
}

// Serve sends the initial screen and then waits until the session is closed.
// Normally that is the main menu; a reconnecting tab (page reload) opens with
// the "restore" action carrying its persisted destination, which resumes the
// screen it was on instead of dropping the user to the main menu. All further
// rendering happens synchronously inside DeliverAction.
func (s *Session) Serve() {
	// Wait for the client's handshake instead of sending the menu right away:
	// a reconnecting tab (page reload) opens with the "restore" action carrying
	// its persisted destination, which resumes the screen it was on rather than
	// dropping the user to the main menu. The wait is bounded so a client that
	// never sends anything still gets the menu; after the deadline any restore
	// that arrives late is handled through the select path in handleSelect.
	// All further rendering happens synchronously inside DeliverAction.
	deadline := time.NewTimer(150 * time.Millisecond)
	defer deadline.Stop()
	for {
		s.mu.Lock()
		rendered := s.lastState != nil || s.closed
		s.mu.Unlock()
		if rendered {
			break
		}
		select {
		case <-s.quit:
			return
		case <-deadline.C:
			s.mu.Lock()
			still := s.lastState == nil && !s.closed
			s.mu.Unlock()
			if still {
				s.sendState(s.menuState())
			}
		}
	}
	<-s.quit
}

// resumeScreen reopens the screen the tab was on before the page reload. The
// preferred source is the exact view model the previous session pushed (kept
// in the hub keyed by the browser's tab id); when the server restarted or the
// entry expired, the destination the client persisted in localStorage is
// rebuilt from scratch (restoreView). Returns false when nothing can be
// resumed — the caller then shows the main menu.
func (s *Session) resumeScreen(dest string) bool {
	dest = strings.TrimSpace(dest)
	// Prefer the exact view model the previous session pushed for this tab;
	// fall back to rebuilding the screen from its persisted destination.
	if e := s.hub.cached(s.tab); e != nil && resumableView(e.state.View) {
		if dest == "" || e.dest == dest {
			// Mark the copy so sendState re-caches it under this session's
			// lastDest (below), keeping subsequent reloads aligned.
			shallow := *e.state
			shallow.Resumed = true
			s.lastDest = e.dest
			s.sendState(&shallow)
			return true
		}
		// The client remembers a different screen than the cache holds (e.g.
		// it reloaded before the last push arrived). Drop the stale entry so
		// the rebuilt view below is cached instead.
		s.hub.forget(s.tab)
	}
	if r := s.restoreView(dest); r != nil {
		s.lastDest = dest
		s.sendState(r)
		return true
	}
	return false
}

// resumableView reports whether a rendered view survives a reload. Screens
// built around an in-flight interaction (an open quiz question, the study
// deck, a reset confirmation) are deliberately not resumed: their prompts
// belong to the old session and would render a card with no live state
// behind it.
func resumableView(view string) bool {
	switch view {
	case ViewMenu, ViewLevels, ViewTable, ViewPhraseList, ViewDialogues, ViewDict, ViewGrammar:
		return true
	}
	return false
}

// restoreView rebuilds a static screen from its persisted select destination
// ("section:hiragana", "levels:phrases", "table:katakana", …). It mirrors the
// handlers in select.go but returns the state instead of sending it, so both
// the cached-state miss and a plain reopen share one code path. Unknown or
// interactive destinations yield nil.
func (s *Session) restoreView(dest string) *State {
	switch {
	case dest == app.DestMainMenu:
		return s.menuState()
	case strings.HasPrefix(dest, levelsPrefix):
		name := strings.TrimPrefix(dest, levelsPrefix)
		if name == "phrases" {
			return s.courseLevelsState(s.phraseCourse())
		}
		var sc *scriptSpec
		switch name {
		case "hiragana":
			sc = &s.hiraScr
		case "katakana":
			sc = &s.kataScr
		default:
			return nil
		}
		return s.courseLevelsState(course(sc))
	case dest == phraseSection:
		return s.phraseSectionState()
	case strings.HasPrefix(dest, sectionPrefix):
		switch strings.TrimPrefix(dest, sectionPrefix) {
		case "hiragana":
			return s.sectionState(&s.hiraScr)
		case "katakana":
			return s.sectionState(&s.kataScr)
		}
		return nil
	case strings.HasPrefix(dest, tablePrefix):
		switch strings.TrimPrefix(dest, tablePrefix) {
		case "hiragana":
			return s.kanaTableState(&s.hiraScr)
		case "katakana":
			return s.kanaTableState(&s.kataScr)
		}
		return nil
	case dest == listPrefix+"phrases":
		return s.phraseListState()
	case dest == dialogPrefix+"phrases":
		return s.dialoguesState()
	case dest == dictPrefix+"phrases":
		return s.dictState()
	case dest == grammarPrefix+"phrases":
		return s.grammarState("")
	}
	return nil
}

// Close terminates the session and closes the transport. Safe to call twice.
func (s *Session) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		close(s.quit)
		_ = s.c.send(wsMessage{Type: "closed"})
		_ = s.c.closeWrite()
		if s.hub != nil {
			s.hub.unregister(s)
		}
	})
}

// IsClosed reports whether the session has been terminated.
func (s *Session) IsClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// DeliverAction applies one browser action and pushes the resulting state
// back to the client. It returns false when the session is dead (the read
// loop then tears the connection down).
func (s *Session) DeliverAction(m wsMessage) bool {
	if s.IsClosed() {
		return false
	}
	// Reconnect handshake: a reloading tab sends its persisted destination
	// before any other action. Resume that screen instead of the main menu.
	if m.Type == "restore" {
		s.restore = strings.TrimSpace(m.Restore)
		// The frame may also read as a plain select (the client puts the
		// persisted destination in both fields); prefer the explicit one.
		dest := s.restore
		if v := strings.TrimSpace(m.Value); v != "" {
			dest = v
		}
		if dest == app.DestMainMenu || dest == app.DestRestore {
			dest = s.restore
		}
		// A restore for a brand-new connection counts as navigation too, so
		// later frames (and the resume cache) stay aligned with this screen.
		s.lastDest = dest
		if s.resumeScreen(dest) {
			return true
		}
		// Nothing to resume (unknown or interactive destination): never leave
		// the reloading tab hanging on a blank screen — show the main menu.
		return s.sendState(s.menuState())
	}
	a, ok := decodeAction(m)
	if !ok {
		return true
	}
	s.actMu.Lock()
	defer s.actMu.Unlock()

	switch a.kind {
	case ActionSelect:
		return s.handleSelect(a.value)
	case ActionAnswer:
		return s.handleAnswer(a.value)
	case ActionConfirm:
		return s.handleConfirm(a.confirmed)
	}
	return true
}

// ---------- rendering helpers ----------

func (s *Session) sendState(st *State) bool {
	if s.IsClosed() {
		return false
	}
	st.Progress = s.progressInfo()
	s.lastState = st
	// Keep the screen around so a page reload in this tab can resume it. A
	// resumed cached state may still carry the previous session's progress
	// counters; stamp the fresh ones and re-cache it under the destination
	// being restored, so later reloads keep resuming this same screen.
	if st.Resumed {
		st.Resumed = false
	}
	// Only navigation screens update the resume cache. A menu pushed without a
	// preceding select (e.g. Serve's handshake timeout) must not wipe the tab's
	// remembered screen; interactive states leave lastDest untouched so the
	// cache keeps pointing at the section screen behind them.
	if s.hub != nil && s.lastDest != "" && resumableView(st.View) {
		s.hub.remember(s.tab, s.lastDest, st)
	}
	return s.c.send(wsMessage{Type: "state", State: st}) == nil
}

func (s *Session) progressInfo() *ProgressInfo {
	p := s.app.LoadProgress()
	count := func(list []string, table map[string]string) int {
		n := 0
		for _, k := range list {
			if _, ok := table[k]; ok {
				n++
			}
		}
		return n
	}
	return &ProgressInfo{
		HiraganaKnown:  count(p.KnownHiragana, s.hiraScr.table),
		HiraganaTotal:  len(s.hiraScr.table),
		KatakanaKnown:  count(p.KnownKatakana, s.kataScr.table),
		KatakanaTotal:  len(s.kataScr.table),
		PhrasesKnown:   count(p.KnownPhrases, s.phraseTable),
		PhrasesTotal:   len(s.phraseTable),
		DialoguesKnown: count(p.KnownDialogues, dialogueTitleTable()),
		DialoguesTotal: len(data.Dialogues()),
		GrammarRead:    count(p.ReadTopics, grammarTopicTable()),
		GrammarTotal:   len(data.GrammarTopics()),
	}
}

// grammarTopicTable is the set of grammar topic ids, used to count read topics
// and to ignore stored ids that no longer exist in the data.
func grammarTopicTable() map[string]string {
	src := data.GrammarTopics()
	out := make(map[string]string, len(src))
	for _, t := range src {
		out[t.ID] = t.ID
	}
	return out
}

func (s *Session) menuState() *State {
	return &State{
		View:     ViewMenu,
		Title:    "Главное меню",
		Subtitle: "Выберите раздел",
		Menu: []MenuItem{
			{ID: app.DestPhrases, Label: "Учим фразы", Icon: "book"},
			{ID: app.DestHiragana, Label: "Учим хирагану", Icon: "pencil"},
			{ID: app.DestKatakana, Label: "Учим катакану", Icon: "kata"},
		},
		// Progress resets are secondary actions: the client renders them as a
		// compact row of small buttons under the menu instead of full cards.
		Resets: []MenuItem{
			{ID: app.DestResetPhrases, Label: "Фразы", Icon: "reset", Style: "danger"},
			{ID: app.DestResetDialogues, Label: "Диалоги", Icon: "reset", Style: "danger"},
			{ID: app.DestResetHiragana, Label: "Хирагана", Icon: "reset", Style: "danger"},
			{ID: app.DestResetKatakana, Label: "Катакана", Icon: "reset", Style: "danger"},
		},
	}
}

// Awaiting states of the session interaction state machine.
const (
	awaitNone     = ""         // idle: no pending interaction
	awaitAnswer   = "answer"   // waiting for a quiz answer
	awaitFeedback = "feedback" // showing the answer result, waiting for continue
	awaitConfirm  = "confirm"  // waiting for a yes/no confirmation
	awaitStudy    = "study"    // level study phase: browsing cards before the quiz
)

// levelPrefix marks a select action that starts a concrete exercise level
// (value: "level:hiragana:3"). levelsPrefix opens the level map itself
// ("levels:hiragana"); it is checked before levelPrefix because both share
// the "level" word.
const (
	levelPrefix        = "level:"
	levelsPrefix       = "levels:"
	sectionPrefix      = "section:"       // section menu: kana hub, or the phrases hub
	tablePrefix        = "table:"         // textbook chart of one script
	drillPrefix        = "drill:"         // trainer over a whole script, or the phrase trainer
	listPrefix         = "list:"          // reference list of every phrase
	dictPrefix         = "dict:"          // unique words gathered from the phrases
	dialogPrefix       = "dialogues:"     // scenes composed from the phrase catalog
	dialogueKnowPrefix = "dialogue-know:" // toggle one dialogue's learned mark
	grammarPrefix      = "grammar:"       // theory topics of the phrase section
	grammarReadPrefix  = "grammar-read:"  // open one grammar topic (marks it read)
	phraseSection      = "section:phrases"
)

// stopQuiz clears any pending interaction state before switching views.
func (s *Session) stopQuiz() {
	s.awaiting = awaitNone
	s.prompt = ""
	s.pendingReset = nil
	// Leaving the quiz ends the current rotation: forget which signs/phrases
	// were missed so a fresh start shows plain new material first — never the
	// "Этот материал был сложным" card right after an error screen. The deck
	// bookkeeping (askedTrack) is reset together with it: a new run must draw
	// from a fully shuffled deck, not continue the finished rotation where the
	// last card of the previous run could otherwise reappear immediately with
	// its stale retry badge.
	s.retryPool = map[string]bool{}
	s.askedTrack = map[string]bool{}
	s.lastAsked = ""
	// The level course is bound to one screen at a time; leaving any view
	// abandons the running level (its already-known kana stay persisted).
	s.levelScr = nil
	s.levelCourse = ""
	s.levelNo = 0
	s.levelKana = nil
	s.levelAll = nil
	s.levelDoneFlag = false
	s.levelReview = false
	s.levelRetake = false
	s.drillRepeat = false
	s.levelPassed = nil
	s.studyCards = nil
	s.studyIdx = 0
}
