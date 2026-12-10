// Package web serves the learning application as a graphical web UI. Each
// browser connection gets its own Session. The session owns the whole
// interaction loop: it loads the data sets and the persisted progress,
// renders structured JSON view models to the browser (menu cards, quiz
// questions, statistics tables) and applies the semantic actions coming back
// from it ("select", "answer", "confirm"). No terminal text or emulated
// keystrokes are involved — the interface is a real web app, not a mirror of
// a console screen.
package web

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"

	"test/internal/app"
	"test/internal/data"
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

// resetTarget identifies which persisted list a pending reset clears.
type resetTarget struct {
	label string
	field func(*app.ProgressData) *[]string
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

	// Level-based kana course state (see levelsFor / startLevel).
	levelScr      *scriptSpec     // script of the running level course
	levelNo       int             // current level number (0 = no level active)
	levelKana     []string        // pending quiz pool of the level
	levelAll      map[string]bool // every kana the level covers
	levelDoneFlag bool            // level completion was already persisted
	levelReview   bool            // current level is a test over earlier rows
	levelRetake   bool            // finished lesson played again: every sign is asked
	drillRepeat   bool            // free trainer run over a fully learned script
	levelPassed   map[string]bool // kana answered correctly in the current test or retake
	studyCards    []string        // study-phase card order (kana keys)
	studyIdx      int             // currently shown study card (0-based)

	hiraScr, kataScr scriptSpec
	// Cached level schedules of both scripts (the tables are static, so the
	// schedule is built once per session).
	hiraLevels, kataLevels []*data.Level
	phraseTable            map[string]string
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

// trackKey marks a kana/phrase key as already shown in the current run.
func (s *Session) trackKey(k string) {
	if s.askedTrack == nil {
		s.askedTrack = map[string]bool{}
	}
	s.askedTrack[k] = true
}

// pickQuizKey chooses the next quiz prompt out of a candidate pool:
//   - exclude (the just-answered key) is always dropped first;
//   - candidates never shown in this run are preferred over ones already
//     asked, so the deck visibly rotates through fresh material;
//   - within the preferred group the order is shuffled;
//   - when only the excluded key remains, ok is false and the caller ends
//     the rotation instead of repeating the card immediately.
func (s *Session) pickQuizKey(pool []string, exclude string) (k string, ok bool) {
	cand := make([]string, 0, len(pool))
	fresh := make([]string, 0, len(pool))
	for _, key := range pool {
		if key == exclude {
			continue
		}
		cand = append(cand, key)
		if !s.askedTrack[key] {
			fresh = append(fresh, key)
		}
	}
	if len(fresh) > 0 {
		cand = fresh
	}
	if len(cand) == 1 && cand[0] == s.lastAsked && exclude != "" {
		// Only the previous card is left besides the excluded one: end the
		// rotation rather than showing the same prompt twice in a row.
		return "", false
	}
	if len(cand) == 0 {
		return "", false
	}
	rand.Shuffle(len(cand), func(i, j int) { cand[i], cand[j] = cand[j], cand[i] })
	return cand[0], true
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

// discardWriter absorbs the text the shared app flows print; the web UI
// renders structured state instead.
type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }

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

// ---------- select handling ----------

func (s *Session) handleSelect(dest string) bool {
	// "levels:<script>" opens the level map of a kana section; checked first
	// because "levels:" also carries the "level:" prefix.
	if strings.HasPrefix(dest, levelsPrefix) {
		switch strings.TrimPrefix(dest, levelsPrefix) {
		case "hiragana":
			return s.showLevels(&s.hiraScr)
		case "katakana":
			return s.showLevels(&s.kataScr)
		}
		return s.sendState(s.menuState())
	}
	// "level:<script>:<n>" starts one concrete exercise level of a script.
	if strings.HasPrefix(dest, levelPrefix) {
		return s.selectLevel(strings.TrimPrefix(dest, levelPrefix))
	}
	// "section:<name>" is a hub: the kana chart/lessons/trainer, or the
	// phrases menu (trainer, the full list, dialogues and the word dictionary).
	if strings.HasPrefix(dest, sectionPrefix) {
		switch strings.TrimPrefix(dest, sectionPrefix) {
		case "hiragana":
			return s.showSection(&s.hiraScr)
		case "katakana":
			return s.showSection(&s.kataScr)
		case "phrases":
			return s.showPhraseSection()
		}
		return s.sendState(s.menuState())
	}
	// "list:phrases" opens the reference list (translation and speech live
	// in the client; nothing is marked learned from this screen).
	if strings.HasPrefix(dest, listPrefix) {
		if strings.TrimPrefix(dest, listPrefix) == "phrases" {
			return s.showPhraseList()
		}
		return s.sendState(s.menuState())
	}
	// "dict:phrases" opens the dictionary of unique words from the phrases.
	if strings.HasPrefix(dest, dictPrefix) {
		if strings.TrimPrefix(dest, dictPrefix) == "phrases" {
			return s.showPhraseDict()
		}
		return s.sendState(s.menuState())
	}
	// "dialogues:phrases" opens scenes built from the phrase catalog.
	if strings.HasPrefix(dest, dialogPrefix) {
		if strings.TrimPrefix(dest, dialogPrefix) == "phrases" {
			return s.showDialogues()
		}
		return s.sendState(s.menuState())
	}
	// "dialogue-know:<title>" toggles the learned mark of one dialogue.
	if strings.HasPrefix(dest, dialogueKnowPrefix) {
		return s.toggleDialogueKnown(strings.TrimPrefix(dest, dialogueKnowPrefix))
	}
	// "table:<script>" opens the textbook chart (every sign and its sound).
	if strings.HasPrefix(dest, tablePrefix) {
		switch strings.TrimPrefix(dest, tablePrefix) {
		case "hiragana":
			return s.showKanaTable(&s.hiraScr)
		case "katakana":
			return s.showKanaTable(&s.kataScr)
		}
		return s.sendState(s.menuState())
	}
	// "drill:<name>" starts a trainer: every symbol of one script, or phrases.
	if strings.HasPrefix(dest, drillPrefix) {
		switch strings.TrimPrefix(dest, drillPrefix) {
		case "hiragana":
			return s.startKanaQuiz(&s.hiraScr)
		case "katakana":
			return s.startKanaQuiz(&s.kataScr)
		case "phrases":
			return s.startPhrases()
		}
		return s.sendState(s.menuState())
	}
	switch dest {
	case app.DestMainMenu:
		s.stopQuiz()
		return s.sendState(s.menuState())
	case app.DestQuit:
		return s.closeWithGoodbye()
	case app.DestPhrases:
		return s.startPhrases()
	case app.DestHiragana:
		return s.startKanaQuiz(&s.hiraScr)
	case app.DestKatakana:
		return s.startKanaQuiz(&s.kataScr)
	case app.DestResetHiragana:
		return s.startReset("Хирагана", "все выученные знаки и пройденные уровни будут сброшены.", &s.hiraScr)
	case app.DestResetKatakana:
		return s.startReset("Катакана", "все выученные знаки и пройденные уровни будут сброшены.", &s.kataScr)
	case app.DestResetPhrases:
		return s.startReset("Фразы", "все выученные фразы будут снова показаны.", nil)
	case app.DestResetDialogues:
		return s.startResetDialogues()
	default:
		return s.sendState(s.menuState())
	}
}

// closeWithGoodbye ends the session after telling the client to show the
// goodbye screen (the read loop keeps the socket open long enough to flush).
func (s *Session) closeWithGoodbye() bool {
	ok := s.c.send(wsMessage{Type: "state", State: &State{
		View:  ViewDone,
		Title: "До встречи!",
		Done:  &DoneInfo{Message: "Сессия завершена. Обновите страницу, чтобы начать заново."},
	}})
	s.Close()
	return ok == nil
}

// showSection renders the hub of one kana script: the chart, the level
// course, or the trainer that asks every symbol.
func (s *Session) showSection(sc *scriptSpec) bool {
	s.stopQuiz()
	title := "Учим хирагану"
	if sc.name == "katakana" {
		title = "Учим катакану"
	}
	return s.sendState(&State{
		View:     ViewMenu,
		Title:    title,
		Subtitle: "Таблица со звуками, уроки по рядам или тренажёр по всем символам",
		Back:     app.DestMainMenu,
		Menu: []MenuItem{
			{ID: tablePrefix + sc.name, Label: "Таблица", Hint: "Все знаки и их звучание", Icon: "table"},
			{ID: levelsPrefix + sc.name, Label: "Уроки", Hint: "Уровни по рядам гоудзюон", Icon: "pencil"},
			{ID: drillPrefix + sc.name, Label: "Тренажёр", Hint: "Все символы вперемешку", Icon: "play"},
		},
	})
}

// showKanaTable renders the textbook chart of one script. Each cell carries
// the sign and the reading that is its sound; the client speaks the sign.
func (s *Session) showKanaTable(sc *scriptSpec) bool {
	s.stopQuiz()
	return s.sendState(&State{
		View:     ViewTable,
		Title:    "Таблица · " + sc.title,
		Subtitle: "Нажмите на знак, чтобы услышать, как он звучит",
		Back:     sectionPrefix + sc.name,
		Chart:    kanaChart(sc),
	})
}

// kanaChart builds the textbook grid (five vowel columns) for one script.
func kanaChart(sc *scriptSpec) *KanaChart {
	raw := data.GojuonChart(sc.table)
	rows := make([]ChartRow, 0, len(raw))
	for _, r := range raw {
		cells := make([]ChartCell, len(r.Cells))
		for i, c := range r.Cells {
			cells[i] = ChartCell{Symbol: c.Symbol, Reading: c.Reading}
		}
		rows = append(rows, ChartRow{Label: r.Label, Cells: cells})
	}
	return &KanaChart{Section: sc.name, Columns: data.GojuonColumns, Rows: rows}
}

// quizBack is where the header back button leads during a kana exercise:
// the level list while a lesson is running, otherwise the section hub.
func (s *Session) quizBack(sc *scriptSpec) string {
	if s.levelScr != nil {
		return levelsPrefix + sc.name
	}
	return sectionPrefix + sc.name
}

// ---------- kana levels ----------

// scriptLevels returns the exercise level schedule of one script. The result
// is cached per session because the underlying tables are static and building
// the schedule on every state push would be wasteful.
func (s *Session) scriptLevels(sc *scriptSpec) []*data.Level {
	if sc.name == "katakana" {
		if s.kataLevels == nil {
			s.kataLevels = data.ScriptLevels(sc.table, true)
		}
		return s.kataLevels
	}
	if s.hiraLevels == nil {
		s.hiraLevels = data.ScriptLevels(sc.table, false)
	}
	return s.hiraLevels
}

// showLevels renders the level picker of a script section.
func (s *Session) showLevels(sc *scriptSpec) bool {
	s.stopQuiz()
	p := s.app.LoadProgress()
	known := s.knownSet(sc.table, *sc.knownField(&p))
	levels := s.scriptLevels(sc)
	list := make([]LevelCard, 0, len(levels))
	for _, l := range levels {
		k := 0
		for kk := range l.Kana {
			if known[kk] {
				k++
			}
		}
		// A study level is done once every sign is known. A stored completion
		// flag is not enough: a lesson that later gains a sign (ン joined ワ)
		// must open again until that sign is learned. A test is done only
		// after the user passes it: the signs are already known from earlier
		// lessons, so "all known" must not skip the test or unlock what follows.
		// The progress bar of a test counts this test only. Signs answered in
		// an earlier test do not fill a later one that has not been taken.
		completed := k >= len(l.Kana)
		if l.Review {
			completed = p.LevelCompleted(sc.name, l.Number)
			if completed {
				k = len(l.Kana)
			} else {
				k = 0
			}
		}
		// A level unlocks when everything before it is completed; the first
		// level is always open. Completed levels stay replayable.
		locked := !completed && l.Number > 1 && !s.levelUnlocked(sc, levels, known, p, l.Number)
		newCount := 0
		if l.NewKana != nil {
			for kk := range l.NewKana {
				if !known[kk] {
					newCount++
				}
			}
		}
		list = append(list, LevelCard{
			Number:   l.Number,
			Label:    l.Label,
			Review:   l.Review,
			NewCount: newCount,
			Known:    k,
			Total:    len(l.Kana),
			Locked:   locked,
			Done:     completed,
		})
	}
	return s.sendState(&State{
		View:     ViewLevels,
		Title:    "Уровни · " + sc.title,
		Subtitle: "Сначала изучите знаки уровня, затем найдите нужное чтение",
		Back:     sectionPrefix + sc.name,
		Levels:   &LevelList{Section: sc.name, Levels: list},
	})
}

// selectLevel parses "hiragana:3" and starts that level (study phase first).
func (s *Session) selectLevel(arg string) bool {
	parts := strings.SplitN(arg, ":", 2)
	if len(parts) != 2 {
		return s.sendState(s.menuState())
	}
	var sc *scriptSpec
	switch parts[0] {
	case "hiragana":
		sc = &s.hiraScr
	case "katakana":
		sc = &s.kataScr
	default:
		return s.sendState(s.menuState())
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < 1 {
		return s.showLevels(sc)
	}
	levels := s.scriptLevels(sc)
	if n > len(levels) {
		return s.showLevels(sc)
	}
	// Enforce the unlock rule server-side as well, so a stale client cannot
	// jump ahead of the schedule.
	p := s.app.LoadProgress()
	known := s.knownSet(sc.table, *sc.knownField(&p))
	if n > 1 && !s.levelUnlocked(sc, levels, known, p, n) {
		return s.showLevels(sc)
	}
	s.startLevel(sc, levels[n-1], known)
	// A test asks for the readings straight away. A finished lesson does too:
	// replaying it means answering every sign again, not browsing the cards
	// that already show the readings.
	if levels[n-1].Review || s.levelRetake {
		return s.beginLevelQuiz()
	}
	return s.sendStudyState()
}

// levelUnlocked reports whether level n (1-based) may be started. The lesson
// just before it must be finished: a test only after it was passed, a study
// lesson only once every sign is known. A stored completion flag does not
// replace a sign that lesson has since gained. Earlier study lessons must be
// fully known as well, so a sign added to an earlier lesson keeps the rest
// of the course closed until it is learned.
func (s *Session) levelUnlocked(sc *scriptSpec, levels []*data.Level, known map[string]bool, p app.ProgressData, n int) bool {
	if n <= 1 {
		return true
	}
	prev := levels[n-2]
	if prev.Review {
		if !p.LevelCompleted(sc.name, prev.Number) {
			return false
		}
	} else if !kanaKnown(prev.Kana, known) {
		return false
	}
	for _, earlier := range levels[:n-2] {
		if earlier.Review || kanaKnown(earlier.Kana, known) {
			continue
		}
		return false
	}
	return true
}

// kanaKnown reports whether every sign of a lesson is in the known set.
func kanaKnown(kana map[string]string, known map[string]bool) bool {
	for kk := range kana {
		if !known[kk] {
			return false
		}
	}
	return true
}

// startLevel prepares the study phase of a level: every covered kana becomes
// a card (new ones flagged), then the user browses them before the quiz.
func (s *Session) startLevel(sc *scriptSpec, l *data.Level, known map[string]bool) {
	s.retryPool = map[string]bool{}
	s.lastAsked = ""
	s.levelScr = sc
	s.levelNo = l.Number
	s.levelAll = map[string]bool{}
	for kk := range l.Kana {
		s.levelAll[kk] = true
	}
	s.levelDoneFlag = false
	s.levelReview = l.Review
	s.levelRetake = !l.Review && len(l.Kana) > 0
	if s.levelRetake {
		for kk := range l.Kana {
			if !known[kk] {
				s.levelRetake = false
				break
			}
		}
	}
	s.levelPassed = map[string]bool{}
	// Cards follow the gojuon learning order; previously known kana come last
	// so the fresh material sits at the front of the study deck.
	fresh, rest := []string{}, []string{}
	for _, kk := range data.OrderKana(l.Kana, sc.name == "katakana") {
		if known[kk] {
			rest = append(rest, kk)
		} else {
			fresh = append(fresh, kk)
		}
	}
	s.studyCards = append(fresh, rest...)
	s.studyIdx = 0
	s.awaiting = awaitStudy
}

// sendStudyState renders the current study card. When the whole script is
// already learned the deck can be empty — then skip straight to the level
// completion screen instead of showing an empty study view.
func (s *Session) sendStudyState() bool {
	sc := s.levelScr
	if sc == nil {
		return s.sendState(s.menuState())
	}
	if len(s.studyCards) == 0 {
		return s.finishLevel(nil)
	}
	if s.studyIdx >= len(s.studyCards) {
		s.studyIdx = len(s.studyCards) - 1
	}
	p := s.app.LoadProgress()
	known := s.knownSet(sc.table, *sc.knownField(&p))
	cards := make([]StudyCard, 0, len(s.studyCards))
	for _, kk := range s.studyCards {
		cards = append(cards, StudyCard{Symbol: kk, Reading: sc.table[kk], IsNew: !known[kk]})
	}
	s.awaiting = awaitStudy
	return s.sendState(&State{
		View:  ViewStudy,
		Title: sc.title,
		Back:  levelsPrefix + sc.name,
		Study: &StudyInfo{
			Section:    sc.name,
			Level:      s.levelNo,
			LevelLabel: fmt.Sprintf("Уровень %d · знак %d из %d", s.levelNo, s.studyIdx+1, len(s.studyCards)),
			Cards:      cards,
			Index:      s.studyIdx,
		},
	})
}

// handleStudyAction processes navigation inside the study phase: next/prev
// card, jumping to the quiz, or leaving back to the level list.
func (s *Session) handleStudyAction(value string) bool {
	switch value {
	case "next":
		if s.studyIdx+1 < len(s.studyCards) {
			s.studyIdx++
			return s.sendStudyState()
		}
		return s.beginLevelQuiz()
	case "prev":
		if s.studyIdx > 0 {
			s.studyIdx--
			return s.sendStudyState()
		}
		return s.sendStudyState()
	case "quiz":
		return s.beginLevelQuiz()
	case "levels":
		sc := s.levelScr
		s.stopQuiz()
		if sc == nil {
			return s.sendState(s.menuState())
		}
		return s.showLevels(sc)
	}
	return s.sendStudyState()
}

// levelAsksAll reports whether the running quiz must hear a correct answer
// for every sign in this run. That is a test, and also a lesson the user
// already finished and opened again.
func (s *Session) levelAsksAll() bool {
	return s.levelReview || s.levelRetake
}

// beginLevelQuiz transitions from the study phase to the quiz: the pending
// pool is every level kana that is not known yet. A fully known level ends
// immediately with the completion screen.
//
// A test, and a lesson being retaken, ask every sign. A sign leaves the pool
// only after a correct answer in this run (levelPassed), not because it was
// known before.
func (s *Session) beginLevelQuiz() bool {
	sc := s.levelScr
	p := s.app.LoadProgress()
	known := s.knownSet(sc.table, *sc.knownField(&p))
	pool := make([]string, 0, len(s.levelAll))
	for _, kk := range data.OrderKana(mapFromSet(s.levelAll), sc.name == "katakana") {
		if s.levelAsksAll() || !known[kk] {
			pool = append(pool, kk)
		}
	}
	if len(pool) == 0 {
		return s.finishLevel(known)
	}
	if s.levelAsksAll() {
		s.levelPassed = map[string]bool{}
		s.askedTrack = map[string]bool{}
		s.retryPool = map[string]bool{}
		s.lastAsked = ""
	}
	s.levelKana = pool
	return s.askNextLevelKana("")
}

// mapFromSet converts a kana set to a reading-less map usable with
// data.OrderKana (the values are ignored by the ordering).
func mapFromSet(set map[string]bool) map[string]string {
	out := make(map[string]string, len(set))
	for k := range set {
		out[k] = ""
	}
	return out
}

// askNextLevelKana shows the next quiz question of the running level. The
// just-missed kana (exclude) never comes back as the immediate next card;
// when it is the only pending one left, the rotation ends with the results
// screen instead (it stays unknown, so the level is not completed).
func (s *Session) askNextLevelKana(exclude string) bool {
	sc := s.levelScr
	p := s.app.LoadProgress()
	known := s.knownSet(sc.table, *sc.knownField(&p))
	settled := known
	if s.levelAsksAll() {
		settled = s.levelPassed
	}
	pool := make([]string, 0, len(s.levelKana))
	for _, kk := range s.levelKana {
		if !settled[kk] {
			pool = append(pool, kk)
		}
	}
	if exclude != "" {
		pool = withoutKeys(pool, exclude)
	}
	if len(pool) == 0 {
		return s.finishLevel(known)
	}
	k, ok := s.pickQuizKey(pool, exclude)
	if !ok {
		return s.finishLevel(known)
	}
	s.prompt = k
	s.lastAsked = k
	s.trackKey(k)
	s.awaiting = awaitAnswer
	left := poolOfUnknown(s.levelKana, settled)
	hint := fmt.Sprintf("Уровень %d · осталось %d из %d", s.levelNo, left, len(s.levelAll))
	title := sc.title
	if s.levelReview {
		hint = fmt.Sprintf("Тест · осталось %d из %d", left, len(s.levelAll))
		title = "Тест · " + sc.title
	}
	return s.sendState(&State{
		View:  ViewQuiz,
		Title: title,
		Back:  levelsPrefix + sc.name,
		Quiz: &Quiz{
			Kind:    "kana",
			Prompt:  k,
			Input:   true,
			Retry:   s.retryPool[k],
			Section: sc.name,
			Hint:    hint,
			Table:   s.levelQuizTable(sc),
		},
	})
}

// levelQuizTitle is the screen title of a kana question. A test says so;
// the free trainer and ordinary lessons keep the script name.
func (s *Session) levelQuizTitle(sc *scriptSpec) string {
	if s.levelReview {
		return "Тест · " + sc.title
	}
	return sc.title
}

// levelQuizTable is the alphabet shown beside a lesson quiz. A test hides it:
// the readings would sit next to the question the user is supposed to answer.
func (s *Session) levelQuizTable(sc *scriptSpec) []KanaTableRow {
	if s.levelReview {
		return nil
	}
	return kanaTable(sc.table)
}

func poolOfUnknown(pool []string, known map[string]bool) int {
	n := 0
	for _, k := range pool {
		if !known[k] {
			n++
		}
	}
	return n
}

// finishLevel ends the level run. When every covered kana is known the level
// is marked completed in the progress; otherwise the missed signs simply stay
// unknown and the level can be retried. Either way the user sees the level
// results with actions to continue to the next level or return to the list.
func (s *Session) finishLevel(preloadedKnown map[string]bool) bool {
	sc := s.levelScr
	if sc == nil {
		return s.sendState(s.menuState())
	}
	p := s.app.LoadProgress()
	known := preloadedKnown
	if known == nil {
		known = s.knownSet(sc.table, *sc.knownField(&p))
	}
	allKnown := true
	passedAll := true
	if s.levelAsksAll() {
		for kk := range s.levelAll {
			if !s.levelPassed[kk] {
				passedAll = false
				break
			}
		}
		// A retaken lesson was already learned. A missed sign in this run
		// does not wipe that: the lesson stays completed.
		if s.levelReview {
			allKnown = passedAll
		}
	} else {
		for kk := range s.levelAll {
			if !known[kk] {
				allKnown = false
				break
			}
		}
		passedAll = allKnown
	}
	review := s.levelReview
	retake := s.levelRetake
	levelNo := s.levelNo
	levels := s.scriptLevels(sc)
	if allKnown && !s.levelDoneFlag {
		p = s.app.LoadProgress()
		p.MarkLevelCompleted(sc.name, levelNo)
		if err := s.app.SaveProgress(p); err != nil {
			log.Printf("web: save progress: %v", err)
		}
		s.levelDoneFlag = true
	}
	nextOpen := false
	if levelNo < len(levels) {
		p := s.app.LoadProgress()
		nextOpen = s.levelUnlocked(sc, levels, known, p, levelNo+1)
	}
	s.stopQuiz()
	title := fmt.Sprintf("Уровень %d · %s", levelNo, sc.title)
	msg := "Не все знаки уровня пока выучены — повторите уровень ещё раз."
	screenDone := allKnown
	if review {
		title = "Тест · " + sc.title
		msg = "Тест не пройден — ответьте на все знаки верно."
		if allKnown {
			msg = "Тест пройден!"
		}
	} else if retake {
		screenDone = passedAll
		if passedAll {
			msg = "Урок пройден ещё раз!"
		} else {
			msg = "В этот раз не все знаки отвечены верно. Урок можно пройти ещё раз."
		}
	} else if allKnown {
		msg = "Все знаки уровня выучены! Уровень пройден."
	}
	return s.sendState(&State{
		View:  ViewDone,
		Title: title,
		Back:  levelsPrefix + sc.name,
		Done:  &DoneInfo{Message: msg, LevelDone: screenDone, NextOpen: nextOpen, Section: sc.name, Level: levelNo},
	})
}

// ---------- kana quiz ----------

func (s *Session) knownSet(table map[string]string, list []string) map[string]bool {
	known := map[string]bool{}
	for _, k := range list {
		if _, ok := table[k]; ok {
			known[k] = true
		}
	}
	return known
}

// kanaTable builds the full alphabet view model (gojuon rows of symbol and
// reading) that is shown next to every kana exercise question, so the user
// always sees both the whole script and the current task.
func kanaTable(table map[string]string) []KanaTableRow {
	raw := data.KanaTable(table)
	rows := make([]KanaTableRow, 0, len(raw))
	for _, r := range raw {
		cells := make([]StatItem, 0, len(r))
		for _, c := range r {
			cells = append(cells, StatItem{Symbol: c[0], Reading: c[1]})
		}
		rows = append(rows, KanaTableRow{Cells: cells})
	}
	return rows
}

func sortedKeyList(known map[string]bool) []string {
	out := make([]string, 0, len(known))
	for k := range known {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func knownIntersection(known map[string]bool, table map[string]string) int {
	n := 0
	for k := range known {
		if _, ok := table[k]; ok {
			n++
		}
	}
	return n
}

func (s *Session) startKanaQuiz(sc *scriptSpec) bool {
	p := s.app.LoadProgress()
	known := s.knownSet(sc.table, *sc.knownField(&p))
	// A fresh run always starts with an empty rotation: the retry pool is
	// session state ("missed during the current run"), so a kana flagged as
	// difficult in an earlier run must never carry its badge over to a new one.
	s.retryPool = map[string]bool{}
	// A fresh run also starts with an empty rotation deck: every kana is
	// "not yet asked" again, so pickQuizKey draws from the full pool and no
	// stale badge or exclusion leaks across restarts.
	s.askedTrack = map[string]bool{}
	s.lastAsked = ""
	// The trainer keeps working even when the script is fully learned: it turns
	// into a repeat run over every sign (a quick check that nothing was
	// forgotten), instead of dead-ending on a "already learned" screen.
	repeat := len(known) >= len(sc.table)
	return s.askNextKana(sc, known, "", repeat)
}

// askNextKana picks a random unknown kana, stores it as the pending prompt
// and renders the quiz card. Previously wrong kana (retryPool) are preferred
// over new ones (the console-flow behaviour: difficult signs come back until
// they are known), but exclude — the kana just answered incorrectly — is
// never picked again as the immediate next question when any other pending
// kana is available; it returns later in the rotation instead.
//
// The repeat flag marks a trainer run over an already fully learned script:
// every sign joins the pool again so the user can keep drilling, and the
// hint says this is a repetition rather than new material.
func (s *Session) askNextKana(sc *scriptSpec, known map[string]bool, exclude string, repeat bool) bool {
	pool := make([]string, 0, len(sc.table))
	for k := range sc.table {
		if repeat || !known[k] {
			pool = append(pool, k)
		}
	}
	// Within one run the difficult kana (retryPool) are preferred over new
	// ones — the console-flow behaviour: they come back until known. But a
	// kana that has not been shown at all in this run always wins: on a
	// fresh start the whole table is unasked, so the first cards are plain
	// new material and can never carry the "was difficult" badge.
	if fresh := withoutTracked(pool, s.askedTrack); len(fresh) > 0 {
		pool = fresh
	} else if retryLeft := retryKeys(pool, s.retryPool, exclude); len(retryLeft) > 0 {
		pool = retryLeft
	}
	// Never re-ask the kana the user just missed: move on to a different one
	// so the repeated question does not pop up immediately. The exclusion is
	// unconditional (not "only when other candidates remain"): if the missed
	// kana is the last pending one, the rotation finishes with the stats
	// screen instead of showing it again right away — it returns after the
	// next start or a reset, never as the immediate next card.
	if exclude != "" {
		pool = withoutKeys(pool, exclude)
		if fresh := withoutTracked(pool, s.askedTrack); len(fresh) > 0 {
			pool = fresh
		} else if retryLeft := retryKeys(pool, s.retryPool, exclude); len(retryLeft) > 0 {
			pool = retryLeft
		} else if len(pool) == 0 {
			// Only the just-missed kana is left in the retry pool: show it
			// again later in the rotation, but never as this immediate card.
			return s.showKanaStats(sc, known)
		}
	}
	k, ok := s.pickQuizKey(pool, exclude)
	if !ok {
		return s.showKanaStats(sc, known)
	}

	s.prompt = k
	s.lastAsked = k
	s.trackKey(k)
	s.drillRepeat = repeat
	s.awaiting = awaitAnswer
	hint := fmt.Sprintf("Уже выучено: %d из %d", knownIntersection(known, sc.table), len(sc.table))
	if repeat {
		hint = fmt.Sprintf("Повторение · все %d знаков выучены", len(sc.table))
	}
	return s.sendState(&State{
		View:  ViewQuiz,
		Title: sc.title,
		Back:  sectionPrefix + sc.name,
		Quiz: &Quiz{
			Kind:    "kana",
			Prompt:  k,
			Input:   true,
			Retry:   s.retryPool[k],
			Section: sc.name,
			Hint:    hint,
			Table:   kanaTable(sc.table),
		},
	})
}

func (s *Session) handleAnswer(value string) bool {
	// The client acknowledged a feedback screen: show the next question.
	if s.awaiting == awaitFeedback {
		if s.levelScr != nil {
			// Level quiz: continue inside the running level rotation.
			if s.prompt == "" {
				return s.finishLevel(nil)
			}
			exclude := s.prompt
			return s.askNextLevelKana(exclude)
		}
		if s.prompt == "" {
			return s.handleSelect(app.DestMainMenu)
		}
		sc := &s.hiraScr
		if _, ok := sc.table[s.prompt]; !ok {
			sc = &s.kataScr
		}
		if _, ok := sc.table[s.prompt]; !ok {
			return s.handleSelect(app.DestMainMenu)
		}
		p := s.app.LoadProgress()
		known := s.knownSet(sc.table, *sc.knownField(&p))
		// In a normal run the rotation ends with the stats screen once nothing
		// unknown is left. In a repeat run over a fully learned script the whole
		// table is the deck: it ends when every sign has been asked (askNextKana
		// then runs out of candidates), so the drill keeps working after the
		// kana course is finished.
		if !s.drillRepeat && knownIntersection(known, sc.table) >= len(sc.table) {
			return s.showKanaStats(sc, known)
		}
		// The just-answered kana must not come back as the very next question;
		// pass it as the exclusion so the rotation moves on to another one.
		exclude := s.prompt
		return s.askNextKana(sc, known, exclude, s.drillRepeat)
	}

	// Level study phase: the client navigates the deck over the "answer"
	// channel with control values (next / prev / quiz / levels).
	if s.awaiting == awaitStudy {
		return s.handleStudyAction(value)
	}

	if s.awaiting != awaitAnswer || s.prompt == "" {
		return true // stale answer: ignore
	}

	// Phrases flow: the answer carries the choice made for the phrase.
	if strings.HasPrefix(s.prompt, phrasePromptPrefix) {
		return s.handlePhraseChoice(strings.TrimPrefix(s.prompt, phrasePromptPrefix), value)
	}

	// Kana quiz: determine which script the pending prompt belongs to.
	sc := &s.hiraScr
	if _, ok := sc.table[s.prompt]; !ok {
		sc = &s.kataScr
	}
	if _, ok := sc.table[s.prompt]; !ok {
		return true
	}
	p := s.app.LoadProgress()
	known := s.knownSet(sc.table, *sc.knownField(&p))
	answer := strings.ToLower(strings.TrimSpace(value))
	correct := answer == sc.table[s.prompt]

	var feedback *State
	if correct {
		known[s.prompt] = true
		delete(s.retryPool, s.prompt)
		if s.levelAsksAll() {
			if s.levelPassed == nil {
				s.levelPassed = map[string]bool{}
			}
			s.levelPassed[s.prompt] = true
		}
		*sc.knownField(&p) = sortedKeyList(known)
		if err := s.app.SaveProgress(p); err != nil {
			log.Printf("web: save progress: %v", err)
		}
		feedback = &State{View: ViewQuiz, Title: s.levelQuizTitle(sc), Back: s.quizBack(sc), Quiz: &Quiz{
			Kind: "kana", Prompt: s.prompt, Translation: sc.table[s.prompt],
			Hint: "Верно! Отлично!", Input: false, Correct: ptr(true), Section: sc.name,
			Table: s.levelQuizTable(sc),
		}}
		// Pause on the feedback screen so the user sees the result; the client
		// shows a "Продолжить" button that sends another "answer" action.
		s.awaiting = awaitFeedback
		return s.sendState(feedback)
	}

	if strings.TrimSpace(answer) != "" {
		s.retryPool[s.prompt] = true
	}
	feedback = &State{View: ViewQuiz, Title: s.levelQuizTitle(sc), Back: s.quizBack(sc), Quiz: &Quiz{
		Kind: "kana", Prompt: s.prompt, Translation: sc.table[s.prompt],
		Hint: wrongAnswerHint(answer), Input: false, Correct: ptr(false), Section: sc.name,
		Table: s.levelQuizTable(sc),
	}}
	// Pause on the feedback screen so the user sees the correct reading; the
	// client shows a "Продолжить" button that sends another "answer" action.
	s.awaiting = awaitFeedback
	return s.sendState(feedback)
}

// ptr returns a pointer to b, used for the optional *bool field of Quiz.
func ptr(b bool) *bool { return &b }

func wrongAnswerHint(answer string) string {
	if strings.TrimSpace(answer) == "" {
		return "Пустой ответ — попробуйте ещё раз."
	}
	return "Неверно. Этот знак вернётся в очереди позже, но не сразу."
}

// withoutKeys returns a copy of pool with every occurrence of key removed.
func withoutKeys(pool []string, key string) []string {
	out := make([]string, 0, len(pool))
	for _, k := range pool {
		if k != key {
			out = append(out, k)
		}
	}
	return out
}

// withoutTracked returns the candidates that have not been shown during the
// current quiz run yet (the complement of askedTrack), preserving order.
func withoutTracked(candidates []string, asked map[string]bool) []string {
	out := make([]string, 0, len(candidates))
	for _, k := range candidates {
		if !asked[k] {
			out = append(out, k)
		}
	}
	return out
}

// retryKeys returns the keys that were missed earlier in this rotation and
// are still pending, preserving the order of candidates. The just-answered
// key (exclude) is never included: after an error the user must see a
// different element first, so the "was difficult — try again" card can only
// appear later in the queue, never as the immediate next question.
func retryKeys(candidates []string, retried map[string]bool, exclude string) []string {
	out := make([]string, 0, len(retried))
	for _, k := range candidates {
		if retried[k] && k != exclude {
			out = append(out, k)
		}
	}
	return out
}

func (s *Session) showKanaStats(sc *scriptSpec, known map[string]bool) bool {
	s.stopQuiz()

	knownItems := make([]StatItem, 0)
	restItems := make([]StatItem, 0)
	for _, k := range sortedKeyList(known) {
		knownItems = append(knownItems, StatItem{Symbol: k, Reading: sc.table[k]})
	}
	var restKeys []string
	for k := range sc.table {
		if !known[k] {
			restKeys = append(restKeys, k)
		}
	}
	sort.Strings(restKeys)
	for _, k := range restKeys {
		restItems = append(restItems, StatItem{Symbol: k, Reading: sc.table[k]})
	}
	return s.sendState(&State{
		View:  ViewStats,
		Title: "Статистика · " + sc.title,
		Back:  sectionPrefix + sc.name,
		Stats: &Stats{Correct: len(knownItems), Total: len(sc.table), Known: knownItems, Rest: restItems},
	})
}

// ---------- phrases flow ----------

const phrasePromptPrefix = "phrase:"

// showPhraseSection is the hub opened from "Учим фразы": the trainer (the
// flow that used to start immediately), the full phrase list, dialogues
// composed from those phrases, and the dictionary of their words.
func (s *Session) showPhraseSection() bool {
	s.stopQuiz()
	return s.sendState(&State{
		View:     ViewMenu,
		Title:    "Учим фразы",
		Subtitle: "Тренажёр, список, диалоги или словарь слов из фраз",
		Back:     app.DestMainMenu,
		Menu: []MenuItem{
			{ID: drillPrefix + "phrases", Label: "Тренажёр", Hint: "Отмечайте, можете ли перевести", Icon: "play"},
			{ID: listPrefix + "phrases", Label: "Список фраз", Hint: "Перевод и озвучка по нажатию", Icon: "book"},
			{ID: dialogPrefix + "phrases", Label: "Диалоги", Hint: dialogueCountLabel(len(data.Dialogues())), Icon: "chat"},
			{ID: dictPrefix + "phrases", Label: "Словарь", Hint: wordCountLabel(len(data.PhraseDictionary())), Icon: "dict"},
		},
	})
}

// showPhraseList renders every phrase. Opening a row is handled in the
// browser: it reveals the translation and speaks the Japanese text.
func (s *Session) showPhraseList() bool {
	s.stopQuiz()
	return s.sendState(&State{
		View:       ViewPhraseList,
		Title:      "Список фраз",
		Subtitle:   "Нажмите на фразу, чтобы увидеть перевод и услышать её",
		Back:       phraseSection,
		PhraseList: phraseCatalog(),
	})
}

// phraseCatalog groups the phrase tables in a stable order for the list.
func phraseCatalog() *PhraseList {
	sources := []struct {
		label string
		table map[string]string
	}{
		{"Приветствия", data.CommonPhrases},
		{"Еда", data.FoodPhrases},
		{"Одежда", data.ClothesPhrases},
		{"Разное", data.EtcPhrases},
	}
	groups := make([]PhraseGroup, 0, len(sources))
	for _, src := range sources {
		keys := make([]string, 0, len(src.table))
		for k := range src.table {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		items := make([]PhraseItem, len(keys))
		for i, k := range keys {
			items[i] = PhraseItem{Text: k, Translation: src.table[k]}
		}
		groups = append(groups, PhraseGroup{Label: src.label, Items: items})
	}
	return &PhraseList{Groups: groups}
}

// showDialogues renders the scenes composed from the phrase catalog.
// Opening a line is handled in the browser: it reveals the translation and
// speaks the Japanese text.
func (s *Session) showDialogues() bool {
	s.stopQuiz()
	catalog := data.AllPhrases()
	known := s.knownSet(dialogueTitleTable(), s.app.LoadProgress().KnownDialogues)
	src := data.Dialogues()
	cards := make([]DialogueCard, len(src))
	for i, d := range src {
		lines := make([]DialogueTurn, len(d.Lines))
		for j, ln := range d.Lines {
			lines[j] = DialogueTurn{Speaker: ln.Speaker, Text: ln.Text, Translation: catalog[ln.Text]}
		}
		cards[i] = DialogueCard{Title: d.Title, Lines: lines, Known: known[d.Title]}
	}
	return s.sendState(&State{
		View:      ViewDialogues,
		Title:     "Диалоги",
		Subtitle:  "Разверните диалог и отметьте, если он выучен",
		Back:      phraseSection,
		Dialogues: &DialogueList{Dialogues: cards},
	})
}

// toggleDialogueKnown flips the learned mark of one catalog dialogue and
// redraws the list. An unknown title is ignored.
func (s *Session) toggleDialogueKnown(title string) bool {
	titles := dialogueTitleTable()
	if _, ok := titles[title]; !ok {
		return s.showDialogues()
	}
	p := s.app.LoadProgress()
	known := s.knownSet(titles, p.KnownDialogues)
	if known[title] {
		delete(known, title)
	} else {
		known[title] = true
	}
	p.KnownDialogues = sortedKeyList(known)
	if err := s.app.SaveProgress(p); err != nil {
		log.Printf("web: save progress: %v", err)
	}
	return s.showDialogues()
}

// dialogueTitleTable is the set of dialogue titles, used both to count
// progress and to reject marks for titles that are not in the catalog.
func dialogueTitleTable() map[string]string {
	src := data.Dialogues()
	out := make(map[string]string, len(src))
	for _, d := range src {
		out[d.Title] = d.Title
	}
	return out
}

func (s *Session) startResetDialogues() bool {
	s.stopQuiz()
	s.pendingReset = &resetTarget{
		label: "Диалоги",
		field: func(p *app.ProgressData) *[]string { return &p.KnownDialogues },
	}
	s.awaiting = awaitConfirm
	return s.sendState(&State{
		View:   ViewNotice,
		Title:  "Сброс прогресса",
		Back:   app.DestMainMenu,
		Notice: &NoticeInfo{Message: "Прогресс по разделу «Диалоги» будет удалён: все отмеченные диалоги снова станут невыученными.", Confirm: true},
	})
}

// showPhraseDict renders every unique word of the phrase tables. Speech is
// handled in the browser; opening the dictionary does not mark anything learned.
func (s *Session) showPhraseDict() bool {
	s.stopQuiz()
	words := data.PhraseDictionary()
	items := make([]WordItem, len(words))
	for i, w := range words {
		items[i] = WordItem{Text: w.Text, Translation: w.Translation}
	}
	return s.sendState(&State{
		View:     ViewDict,
		Title:    "Словарь",
		Subtitle: "Нажмите на слово, чтобы услышать его",
		Back:     phraseSection,
		Dict:     &WordList{Words: items, Total: len(items)},
	})
}

// wordCountLabel is the dictionary counter, with the Russian plural of «слово».
func wordCountLabel(n int) string {
	return fmt.Sprintf("%d %s", n, ruPlural(n, "слово", "слова", "слов"))
}

func dialogueCountLabel(n int) string {
	return fmt.Sprintf("%d %s из фраз", n, ruPlural(n, "диалог", "диалога", "диалогов"))
}

func ruPlural(n int, one, few, many string) string {
	n %= 100
	if n >= 11 && n <= 14 {
		return many
	}
	switch n % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	default:
		return many
	}
}

func (s *Session) startPhrases() bool {
	// Fresh run: drop any leftover quiz and start with an empty rotation.
	s.stopQuiz()
	return s.askNextPhrase(nil, "")
}

// askNextPhrase picks the next phrase to show. exclude is the phrase the user
// just decided about ("unknown"); it must never come back immediately — the
// rotation has to move on to a different phrase (falling back to exclude only
// when it is the last unknown one left).
func (s *Session) askNextPhrase(retry map[string]bool, exclude string) bool {
	p := s.app.LoadProgress()
	known := s.knownSet(s.phraseTable, p.KnownPhrases)
	if len(known) >= len(s.phraseTable) {
		s.stopQuiz()
		return s.sendState(&State{
			View:  ViewDone,
			Title: "Все фразы выучены!",
			Back:  phraseSection,
			Done:  &DoneInfo{Message: fmt.Sprintf("Вы можете перевести все %d фраз. Отличная работа!", len(s.phraseTable))},
		})
	}
	queue := make([]string, 0, len(s.phraseTable))
	retryLeft := make([]string, 0)
	for k := range s.phraseTable {
		if known[k] {
			continue
		}
		queue = append(queue, k)
		if retry[k] && k != exclude {
			retryLeft = append(retryLeft, k)
		}
	}
	// Same rule as the kana quiz: never-shown phrases of this run come first
	// (a fresh start is always plain new material), only once everything has
	// been asked does the difficult-phrase pool take over.
	pool := queue
	if fresh := withoutTracked(queue, s.askedTrack); len(fresh) > 0 {
		pool = fresh
	} else if len(retryLeft) > 0 {
		pool = retryLeft
	}
	// Never re-show the phrase the user just marked as unknown: pick another
	// one from the pool so the rotation visibly moves forward. The exclusion
	// is unconditional — if the missed phrase is the last unknown one, the
	// flow ends with the "all done" screen instead of repeating it right
	// away; it comes back only after a fresh start or a reset.
	if exclude != "" {
		pool = withoutKeys(pool, exclude)
	}
	k, ok := s.pickQuizKey(pool, exclude)
	if !ok {
		s.stopQuiz()
		return s.sendState(&State{
			View:  ViewDone,
			Title: "Все фразы разобраны!",
			Back:  phraseSection,
			Done:  &DoneInfo{Message: "Оставшиеся сложные фразы вернутся при следующем заходе."},
		})
	}

	s.prompt = phrasePromptPrefix + k
	s.lastAsked = k
	s.trackKey(k)
	s.awaiting = awaitAnswer
	return s.sendState(&State{
		View:  ViewQuiz,
		Title: "Фразы",
		Back:  phraseSection,
		Quiz: &Quiz{
			Kind:    "phrase",
			Prompt:  k,
			Input:   true, // show the phrase action buttons (know / show / unknown / menu)
			Section: "phrases",
			Hint:    fmt.Sprintf("Уже выучено: %d из %d", knownIntersection(known, s.phraseTable), len(s.phraseTable)),
			Retry:   retry[k],
		},
	})
}

// handlePhraseChoice processes a button choice for the pending phrase:
// "know" marks it learned, "show" reveals the translation (staying on the
// same phrase), "unknown" puts it at the end of the rotation, "menu" leaves
// the flow.
func (s *Session) handlePhraseChoice(key, choice string) bool {
	value, ok := s.phraseTable[key]
	if !ok {
		return true
	}
	switch choice {
	case "show":
		// Reveal the translation but keep the phrase in front of the user:
		// the action buttons stay visible so they can still confirm ("know")
		// or skip ("unknown") this very phrase before moving on to the next
		// one. The session remains in awaitAnswer for this phrase.
		p := s.app.LoadProgress()
		known := s.knownSet(s.phraseTable, p.KnownPhrases)
		return s.sendState(&State{View: ViewQuiz, Title: "Фразы", Back: phraseSection, Quiz: &Quiz{
			Kind:        "phrase",
			Prompt:      key,
			Translation: value,
			Section:     "phrases",
			Input:       true,
			Hint:        fmt.Sprintf("Уже выучено: %d из %d", knownIntersection(known, s.phraseTable), len(s.phraseTable)),
		}})
	case "menu":
		s.stopQuiz()
		return s.sendState(s.menuState())
	case "know", "unknown":
		p := s.app.LoadProgress()
		known := s.knownSet(s.phraseTable, p.KnownPhrases)
		retry := map[string]bool{}
		if choice == "know" {
			known[key] = true
			p.KnownPhrases = sortedKeyList(known)
			if err := s.app.SaveProgress(p); err != nil {
				log.Printf("web: save progress: %v", err)
			}
		} else {
			retry[key] = true
		}
		s.stopQuiz()
		return s.askNextPhrase(retry, key)
	}
	return true
}

// ---------- reset flows ----------

func (s *Session) startReset(label, detail string, sc *scriptSpec) bool {
	s.stopQuiz()
	t := &resetTarget{label: label}
	if sc != nil {
		t.field = sc.knownField
	} else {
		t.field = func(p *app.ProgressData) *[]string { return &p.KnownPhrases }
	}
	s.pendingReset = t
	s.awaiting = awaitConfirm
	return s.sendState(&State{
		View:   ViewNotice,
		Title:  "Сброс прогресса",
		Back:   app.DestMainMenu,
		Notice: &NoticeInfo{Message: "Прогресс по разделу «" + label + "» будет удалён: " + detail, Confirm: true},
	})
}

func (s *Session) handleConfirm(yes bool) bool {
	if s.awaiting != awaitConfirm || s.pendingReset == nil {
		return true
	}
	t := s.pendingReset
	s.stopQuiz()

	if yes {
		p := s.app.LoadProgress()
		*t.field(&p) = nil
		if err := s.app.SaveProgress(p); err != nil {
			return s.sendState(&State{View: ViewNotice, Title: "Ошибка", Back: app.DestMainMenu,
				Notice: &NoticeInfo{Message: fmt.Sprintf("Не удалось сбросить прогресс: %v", err)}})
		}
		s.retryPool = map[string]bool{}
	}
	return s.sendState(s.menuState())
}
