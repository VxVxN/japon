package web

import (
	"fmt"
	"log"
	"sort"
	"strings"

	"japan/internal/app"
	"japan/internal/data"
)

// showKanaTable renders the textbook chart of one script. Each cell carries
// the sign and the reading that is its sound; the client speaks the sign.
func (s *Session) showKanaTable(sc *scriptSpec) bool {
	s.stopQuiz()
	return s.sendState(s.kanaTableState(sc))
}

// kanaTableState builds the chart view model without sending it, so a
// reloading tab can resume this screen (restoreView).
func (s *Session) kanaTableState(sc *scriptSpec) *State {
	return &State{
		View:     ViewTable,
		Title:    "Таблица · " + sc.title,
		Subtitle: "Нажмите на знак, чтобы услышать, как он звучит",
		Back:     sectionPrefix + sc.name,
		Chart:    kanaChart(sc),
	}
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

// sortedTableKeys lists every key of a script table in stable order.
func sortedTableKeys(table map[string]string) []string {
	out := make([]string, 0, len(table))
	for k := range table {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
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
	// When the whole script is already known the trainer does not dead-end on
	// an "already learned" screen: it starts a repeat run over all signs, so
	// the user can drill the script again without resetting the progress. The
	// known set is emptied only for the rotation deck — the real progress
	// stays untouched and the hint still shows how many signs are mastered.
	s.drillRepeat = len(known) >= len(sc.table)
	if s.drillRepeat {
		known = map[string]bool{}
	}
	return s.askNextKana(sc, known, "")
}

// askNextKana picks the next unknown kana and renders the quiz card.
// Signs missed earlier in this run are preferred once every sign has been
// shown, but exclude — the kana just answered incorrectly — is never the
// immediate next question while any other pending kana remains.
func (s *Session) askNextKana(sc *scriptSpec, known map[string]bool, exclude string) bool {
	pool := make([]string, 0, len(sc.table))
	for k := range sc.table {
		if !known[k] {
			pool = append(pool, k)
		}
	}
	// Unseen signs of this run come first. After that, signs missed earlier
	// come back until they are known. A fresh start is entirely unseen, so
	// the first cards cannot carry the "was difficult" badge.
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
		} else if len(pool) == 0 && !s.drillRepeat {
			// Only the just-missed kana is left in the retry pool: show it
			// again later in the rotation, but never as this immediate card.
			return s.showKanaStats(sc, known)
		} else if len(pool) == 0 {
			// Repeat run over a fully learned script: every sign has been
			// asked during this cycle and none is pending in the retry pool,
			// so the deck would be empty. Instead of ending after a single
			// question, start a new cycle over the whole table — the trainer
			// keeps working while all signs are known. The just-answered
			// sign is still excluded from this immediate card.
			s.askedTrack = map[string]bool{}
			for k := range sc.table {
				pool = append(pool, k)
			}
			pool = withoutKeys(pool, exclude)
		}
	}
	k, ok := s.pickQuizKey(pool, exclude)
	if !ok {
		return s.showKanaStats(sc, known)
	}

	s.prompt = k
	s.lastAsked = k
	s.trackKey(k)
	s.awaiting = awaitAnswer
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
			Hint:    s.kanaProgressHint(sc, known),
			Table:   kanaTable(sc.table),
		},
	})
}

// kanaProgressHint is the counter line above a free-trainer question. During a
// repeat run over a fully learned script `known` is the emptied rotation deck,
// so the mastered count is taken from the saved progress instead — the hint
// must keep showing how many signs the user actually knows.
func (s *Session) kanaProgressHint(sc *scriptSpec, known map[string]bool) string {
	mastered := knownIntersection(known, sc.table)
	if s.drillRepeat {
		p := s.app.LoadProgress()
		mastered = knownIntersection(s.knownSet(sc.table, *sc.knownField(&p)), sc.table)
	}
	if s.drillRepeat {
		return fmt.Sprintf("Повтор · %d из %d знаков уже выучено", mastered, len(sc.table))
	}
	return fmt.Sprintf("%d из %d знаков известно", mastered, len(sc.table))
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
		if s.drillRepeat {
			// Repeat run over a fully learned script: the rotation deck is
			// the whole table and never shrinks (progress is untouched), so
			// the "everything known" check below must not end the run. Keep
			// asking until the rotation itself runs out; the fresh/retry
			// ordering inside askNextKana then cycles missed signs back and
			// eventually reaches the stats screen. The real progress stays
			// in `known` and still shows in the hint.
			exclude := s.prompt
			return s.askNextKana(sc, known, exclude)
		}
		if knownIntersection(known, sc.table) >= len(sc.table) {
			return s.showKanaStats(sc, known)
		}
		// The just-answered kana must not come back as the very next question;
		// pass it as the exclusion so the rotation moves on to another one.
		exclude := s.prompt
		return s.askNextKana(sc, known, exclude)
	}

	// Level study phase: the client navigates the deck over the "answer"
	// channel with control values (next / prev / quiz / levels).
	if s.awaiting == awaitStudy {
		return s.handleStudyAction(value)
	}

	if s.awaiting != awaitAnswer || s.prompt == "" {
		return true // stale answer: ignore
	}

	// Phrases flow: the answer carries the choice made for the phrase. While a
	// phrase level runs the choice belongs to that level — dispatching purely by
	// the prompt prefix handed it to the free trainer, whose next card comes from
	// the whole catalog and silently pulled the user out of the lesson.
	if strings.HasPrefix(s.prompt, phrasePromptPrefix) {
		key := strings.TrimPrefix(s.prompt, phrasePromptPrefix)
		if s.activeCourse() != nil && !s.activeCourse().kanaQuiz {
			return s.handleLevelPhraseChoice(key, value)
		}
		return s.handlePhraseChoice(key, value)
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
