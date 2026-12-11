// Package web serves the learning application over HTTP and WebSocket.
// Each browser connection owns a Session: it loads progress, pushes JSON
// view models, and applies the actions the page sends back (select, answer,
// confirm).
package web

import (
	"encoding/json"
	"sync"

	"japan/internal/app"
	"japan/internal/data"
)

// wsMessage is one JSON frame exchanged with the browser.
//
// Server -> client: {"type":"state","state":{...}} | {"type":"closed"}.
// Client -> server: {"type":"action","action":"select|answer|confirm","value":...}.
type wsMessage struct {
	Type    string          `json:"type"`
	State   *State          `json:"state,omitempty"`
	Action  string          `json:"action,omitempty"`
	Value   string          `json:"value,omitempty"`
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
// server shuts down.
type hub struct {
	mu       sync.Mutex
	sessions map[*Session]struct{}
	closed   bool
}

func newHub() *hub {
	return &hub{sessions: map[*Session]struct{}{}}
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
func NewSession(c conn, h *hub) *Session {
	s := &Session{
		c:    c,
		hub:  h,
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

// Serve sends the initial menu state and then waits until the session is
// closed. All further rendering happens synchronously inside DeliverAction.
func (s *Session) Serve() {
	s.sendState(s.menuState())
	<-s.quit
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
	}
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
