package web

import (
	"fmt"
	"log"
	"strconv"
	"strings"

	"japan/internal/app"
	"japan/internal/data"
)

// ---------- course adapter ----------

// levelCourseSpec adapts one level-based course — a kana script or the phrase
// catalog — to the shared level engine below. The engine itself only knows
// about items with a display value, a known set, an ordering and a title, so
// the phrase levels reuse the exact same study / quiz / unlock flow as the
// hiragana and katakana courses.
type levelCourseSpec struct {
	name       string // course id used in select actions and progress ("hiragana", "phrases")
	title      string // view title
	table      map[string]string
	knownField func(*app.ProgressData) *[]string
	order      func(keys []string) []string
	kanaQuiz   bool // answers are romaji typed against the table value
}

// course builds the adapter of one kana script.
func course(sc *scriptSpec) *levelCourseSpec {
	return &levelCourseSpec{
		name:       sc.name,
		title:      sc.title,
		table:      sc.table,
		knownField: sc.knownField,
		order: func(keys []string) []string {
			return data.OrderKana(mapFromSet(setOfKeys(keys)), sc.name == "katakana")
		},
		kanaQuiz: true,
	}
}

// phraseCourse builds the adapter of the phrase level course. Phrases come in
// sorted catalog order (the same order the level schedule was built from), and
// their quiz is the self-assessment flow of the trainer, not a typed answer.
func (s *Session) phraseCourse() *levelCourseSpec {
	return &levelCourseSpec{
		name:       "phrases",
		title:      "Фразы",
		table:      s.phraseTable,
		knownField: func(p *app.ProgressData) *[]string { return &p.KnownPhrases },
		order:      func(keys []string) []string { return data.PhraseOrder(mapFromSet(setOfKeys(keys))) },
	}
}

func setOfKeys(keys []string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// scriptLevels returns the cached gojuon level schedule of one kana script
// (the table is static, so the schedule is built once per session).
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

// activeCourse is the level-course adapter of the running level. A kana level
// keeps its script spec, a phrase level only remembers the course id set by
// startLevel; when no level runs there is no active course.
func (s *Session) activeCourse() *levelCourseSpec {
	if s.levelScr != nil {
		return course(s.levelScr)
	}
	if s.levelCourse == "phrases" {
		return s.phraseCourse()
	}
	return nil
}

// courseLevels returns the level schedule of one course in the unified shape:
// kana scripts keep their gojuon schedule, phrases get the catalog schedule
// built by data.PhraseLevels (cached per session like the kana ones).
func (s *Session) courseLevels(c *levelCourseSpec) []*data.Level {
	if c.kanaQuiz {
		var levels []*data.Level
		switch c.name {
		case "katakana":
			levels = s.scriptLevels(&s.kataScr)
		default:
			levels = s.scriptLevels(&s.hiraScr)
		}
		return levels
	}
	if s.phraseLevels == nil {
		s.phraseLevels = data.PhraseLevels()
	}
	levels := make([]*data.Level, 0, len(s.phraseLevels))
	for _, pl := range s.phraseLevels {
		levels = append(levels, &data.Level{Number: pl.Number, Label: pl.Label, Review: pl.Review, Kana: pl.Phrases, NewKana: pl.NewPhrases})
	}
	return levels
}

// showLevels renders the level picker of a script section.
func (s *Session) showLevels(sc *scriptSpec) bool {
	return s.showCourseLevels(course(sc))
}

// showCourseLevels renders the level picker shared by every level course: one
// card per level with its progress, new-item count and lock state.
func (s *Session) showCourseLevels(c *levelCourseSpec) bool {
	s.stopQuiz()
	return s.sendState(s.courseLevelsState(c))
}

// courseLevelsState builds the level picker view model without sending it, so
// a reloading tab can resume this screen (restoreView).
func (s *Session) courseLevelsState(c *levelCourseSpec) *State {
	p := s.app.LoadProgress()
	known := s.knownSet(c.table, *c.knownField(&p))
	levels := s.courseLevels(c)
	list := make([]LevelCard, 0, len(levels))
	for _, l := range levels {
		k := 0
		for kk := range l.Kana {
			if known[kk] {
				k++
			}
		}
		// A study level is done once every item is known. A stored completion
		// flag is not enough: a lesson that later gains an item (ン joined ワ)
		// must open again until that item is learned. A test is done only
		// after the user passes it: the items are already known from earlier
		// lessons, so "all known" must not skip the test or unlock what follows.
		// The progress bar of a test counts this test only. Items answered in
		// an earlier test do not fill a later one that has not been taken.
		completed := k >= len(l.Kana)
		if l.Review {
			completed = p.LevelCompleted(c.name, l.Number)
			if completed {
				k = len(l.Kana)
			} else {
				k = 0
			}
		}
		// A level unlocks when everything before it is completed; the first
		// level is always open. Completed levels stay replayable.
		locked := !completed && l.Number > 1 && !s.levelUnlocked(c, levels, known, p, l.Number)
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
	subtitle := "Сначала изучите знаки уровня, затем найдите нужное чтение"
	if !c.kanaQuiz {
		subtitle = "Сначала просмотрите фразы уровня, затем отметьте, можете ли перевести"
	}
	return &State{
		View:     ViewLevels,
		Title:    "Уровни · " + c.title,
		Subtitle: subtitle,
		Back:     sectionPrefix + c.name,
		Levels:   &LevelList{Section: c.name, Levels: list},
	}
}

// selectLevel parses "hiragana:3" (or "phrases:2") and starts that level
// (study phase first).
func (s *Session) selectLevel(arg string) bool {
	parts := strings.SplitN(arg, ":", 2)
	if len(parts) != 2 {
		return s.sendState(s.menuState())
	}
	var c *levelCourseSpec
	switch parts[0] {
	case "hiragana":
		c = course(&s.hiraScr)
	case "katakana":
		c = course(&s.kataScr)
	case "phrases":
		c = s.phraseCourse()
	default:
		return s.sendState(s.menuState())
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < 1 {
		return s.showCourseLevels(c)
	}
	levels := s.courseLevels(c)
	if n > len(levels) {
		return s.showCourseLevels(c)
	}
	// Enforce the unlock rule server-side as well, so a stale client cannot
	// jump ahead of the schedule.
	p := s.app.LoadProgress()
	known := s.knownSet(c.table, *c.knownField(&p))
	if n > 1 && !s.levelUnlocked(c, levels, known, p, n) {
		return s.showCourseLevels(c)
	}
	s.startLevel(c, levels[n-1], known)
	// A test asks for the answers straight away. A finished lesson does too:
	// replaying it means answering every item again, not browsing the cards
	// that already show the readings.
	if levels[n-1].Review || s.levelRetake {
		return s.beginLevelQuiz()
	}
	return s.sendStudyState()
}

// levelUnlocked reports whether level n (1-based) may be started. The lesson
// just before it must be finished: a test only after it was passed, a study
// lesson only once every item is known. A stored completion flag does not
// replace an item that lesson has since gained. Earlier study lessons must be
// fully known as well, so an item added to an earlier lesson keeps the rest
// of the course closed until it is learned.
func (s *Session) levelUnlocked(c *levelCourseSpec, levels []*data.Level, known map[string]bool, p app.ProgressData, n int) bool {
	if n <= 1 {
		return true
	}
	prev := levels[n-2]
	if prev.Review {
		if !p.LevelCompleted(c.name, prev.Number) {
			return false
		}
	} else if !levelKnown(prev.Kana, known) {
		return false
	}
	for _, earlier := range levels[:n-2] {
		if earlier.Review || levelKnown(earlier.Kana, known) {
			continue
		}
		return false
	}
	return true
}

// levelKnown reports whether every item of a lesson is in the known set.
func levelKnown(items map[string]string, known map[string]bool) bool {
	for kk := range items {
		if !known[kk] {
			return false
		}
	}
	return true
}

// startLevel prepares the study phase of a level: every covered item becomes
// a card (new ones flagged), then the user browses them before the quiz.
func (s *Session) startLevel(c *levelCourseSpec, l *data.Level, known map[string]bool) {
	s.retryPool = map[string]bool{}
	s.lastAsked = ""
	s.levelScr = nil
	s.levelCourse = c.name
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
	// Cards follow the learning order of the course (gojuon for kana, sorted
	// catalog for phrases); previously known items come last so the fresh
	// material sits at the front of the study deck.
	fresh, rest := []string{}, []string{}
	for _, kk := range c.order(sortedKeyList(setFromMap(l.Kana))) {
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

func setFromMap(m map[string]string) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

// sendStudyState renders the current study card. When the whole course is
// already learned the deck can be empty — then skip straight to the level
// completion screen instead of showing an empty study view.
func (s *Session) sendStudyState() bool {
	c := s.activeCourse()
	if c == nil {
		return s.sendState(s.menuState())
	}
	if len(s.studyCards) == 0 {
		return s.finishLevel(nil)
	}
	if s.studyIdx >= len(s.studyCards) {
		s.studyIdx = len(s.studyCards) - 1
	}
	p := s.app.LoadProgress()
	known := s.knownSet(c.table, *c.knownField(&p))
	cards := make([]StudyCard, 0, len(s.studyCards))
	for _, kk := range s.studyCards {
		cards = append(cards, StudyCard{Symbol: kk, Reading: c.table[kk], IsNew: !known[kk]})
	}
	s.awaiting = awaitStudy
	itemWord := "знак"
	if !c.kanaQuiz {
		itemWord = "фраза"
	}
	return s.sendState(&State{
		View:  ViewStudy,
		Title: c.title,
		Back:  levelsPrefix + c.name,
		Study: &StudyInfo{
			Section:    c.name,
			Level:      s.levelNo,
			LevelLabel: fmt.Sprintf("Уровень %d · %s %d из %d", s.levelNo, itemWord, s.studyIdx+1, len(s.studyCards)),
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
		c := s.activeCourse()
		s.stopQuiz()
		if c == nil {
			return s.sendState(s.menuState())
		}
		return s.showCourseLevels(c)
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
// pool is every level item that is not known yet. A fully known level ends
// immediately with the completion screen.
//
// A test, and a lesson being retaken, ask every item. An item leaves the pool
// only after a correct answer in this run (levelPassed), not because it was
// known before.
func (s *Session) beginLevelQuiz() bool {
	c := s.activeCourse()
	if c == nil {
		return s.sendState(s.menuState())
	}
	p := s.app.LoadProgress()
	known := s.knownSet(c.table, *c.knownField(&p))
	pool := make([]string, 0, len(s.levelAll))
	for _, kk := range c.order(sortedKeyList(s.levelAll)) {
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
	if c.kanaQuiz {
		return s.askNextLevelKana("")
	}
	return s.askNextLevelPhrase("")
}

// askNextLevelPhrase shows the next quiz question of a running phrase level:
// the same self-assessment card as the free trainer (know / show / unknown),
// but scoped to the level pool. The just-marked-unknown phrase (exclude) never
// comes back as the immediate next card; when it is the only pending one left,
// the rotation ends with the results screen instead (it stays unknown, so the
// level is not completed).
func (s *Session) askNextLevelPhrase(exclude string) bool {
	c := s.activeCourse()
	if c == nil {
		return s.sendState(s.menuState())
	}
	p := s.app.LoadProgress()
	known := s.knownSet(c.table, *c.knownField(&p))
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
	s.prompt = phrasePromptPrefix + k
	s.lastAsked = k
	s.trackKey(k)
	s.awaiting = awaitAnswer
	left := poolOfUnknown(s.levelKana, settled)
	hint := fmt.Sprintf("Уровень %d · осталось %d из %d", s.levelNo, left, len(s.levelAll))
	title := c.title
	if s.levelReview {
		hint = fmt.Sprintf("Тест · осталось %d из %d", left, len(s.levelAll))
		title = "Тест · " + c.title
	}
	return s.sendState(&State{
		View:  ViewQuiz,
		Title: title,
		Back:  levelsPrefix + c.name,
		Quiz: &Quiz{
			Kind:    "phrase",
			Prompt:  k,
			Input:   true,
			Retry:   s.retryPool[k],
			Section: c.name,
			Hint:    hint,
		},
	})
}

// handleLevelPhraseChoice processes a button choice made on a phrase-level
// question: "know" marks the phrase learned and settles it for the level,
// "show" reveals the translation in place, "unknown" keeps it pending (with
// the retry flag) and moves on, "menu" / "levels" leave the level.
func (s *Session) handleLevelPhraseChoice(key, choice string) bool {
	c := s.activeCourse()
	if c == nil || c.kanaQuiz {
		return s.handlePhraseChoice(key, choice)
	}
	value, ok := c.table[key]
	if !ok {
		return true
	}
	switch choice {
	case "show":
		// Reveal the translation but keep the phrase in front of the user:
		// the buttons stay visible so they can still confirm ("know") or skip
		// ("unknown") this very phrase before moving on.
		p := s.app.LoadProgress()
		known := s.knownSet(c.table, *c.knownField(&p))
		settled := known
		if s.levelAsksAll() {
			settled = s.levelPassed
		}
		left := poolOfUnknown(s.levelKana, settled)
		return s.sendState(&State{View: ViewQuiz, Title: c.title, Back: levelsPrefix + c.name, Quiz: &Quiz{
			Kind:        "phrase",
			Prompt:      key,
			Translation: value,
			Notes:       data.PhraseNotes(key),
			Section:     c.name,
			Input:       true,
			Hint:        fmt.Sprintf("Уровень %d · осталось %d из %d", s.levelNo, left, len(s.levelAll)),
		}})
	case "menu":
		s.stopQuiz()
		return s.sendState(s.menuState())
	case "levels":
		s.stopQuiz()
		return s.showCourseLevels(c)
	case "know", "unknown":
		p := s.app.LoadProgress()
		if choice == "know" {
			// Marking a phrase learned also marks its words learned once the
			// last phrase using them is covered (see learnPhrase).
			s.learnPhrase(&p, key)
			if s.levelPassed == nil {
				s.levelPassed = map[string]bool{}
			}
			s.levelPassed[key] = true
			if err := s.app.SaveProgress(p); err != nil {
				log.Printf("web: save progress: %v", err)
			}
			delete(s.retryPool, key)
			return s.askNextLevelPhrase(key)
		}
		s.retryPool[key] = true
		return s.askNextLevelPhrase(key)
	}
	return true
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

// finishLevel ends the level run. When every covered item is known the level
// is marked completed in the progress; otherwise the missed items simply stay
// unknown and the level can be retried. Either way the user sees the level
// results with actions to continue to the next level or return to the list.
func (s *Session) finishLevel(preloadedKnown map[string]bool) bool {
	c := s.activeCourse()
	if c == nil {
		return s.sendState(s.menuState())
	}
	p := s.app.LoadProgress()
	known := preloadedKnown
	if known == nil {
		known = s.knownSet(c.table, *c.knownField(&p))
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
		// A retaken lesson was already learned. A missed item in this run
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
	levels := s.courseLevels(c)
	if allKnown && !s.levelDoneFlag {
		p = s.app.LoadProgress()
		p.MarkLevelCompleted(c.name, levelNo)
		if err := s.app.SaveProgress(p); err != nil {
			log.Printf("web: save progress: %v", err)
		}
		s.levelDoneFlag = true
		// Passing a level retroactively clears everything before it: reload
		// the saved state so the unlock check below (and the results screen)
		// see the earlier lessons and tests as completed too.
		p = s.app.LoadProgress()
	}
	nextOpen := false
	if levelNo < len(levels) {
		p := s.app.LoadProgress()
		nextOpen = s.levelUnlocked(c, levels, known, p, levelNo+1)
	}
	s.stopQuiz()
	title := fmt.Sprintf("Уровень %d · %s", levelNo, c.title)
	itemWord := "знаки"
	if !c.kanaQuiz {
		itemWord = "фразы"
	}
	msg := fmt.Sprintf("Не все %s уровня пока выучены — повторите уровень ещё раз.", itemWord)
	screenDone := allKnown
	if review {
		title = "Тест · " + c.title
		msg = fmt.Sprintf("Тест не пройден — отметьте все %s верно.", itemWord)
		if allKnown {
			msg = "Тест пройден!"
		}
	} else if retake {
		screenDone = passedAll
		if passedAll {
			msg = "Урок пройден ещё раз!"
		} else {
			msg = fmt.Sprintf("В этот раз не все %s отвечены верно. Урок можно пройти ещё раз.", itemWord)
		}
	} else if allKnown {
		msg = fmt.Sprintf("Все %s уровня выучены! Уровень пройден.", itemWord)
	}
	return s.sendState(&State{
		View:  ViewDone,
		Title: title,
		Back:  levelsPrefix + c.name,
		Done:  &DoneInfo{Message: msg, LevelDone: screenDone, NextOpen: nextOpen, Section: c.name, Level: levelNo},
	})
}
