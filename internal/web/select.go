package web

import (
	"strings"

	"japan/internal/app"
)

func (s *Session) handleSelect(dest string) bool {
	// Remember where the user navigated so a page reload can resume this
	// screen (the client persists it; see app.js / restoreState).
	s.lastDest = dest
	switch {
	case dest == app.DestRestore:
		// The page reloaded and asks to go back to the screen it was on. Prefer
		// the destination carried in this frame (the client persists it and puts
		// it both in "restore" and in the value); fall back to what an earlier
		// "restore" action of this connection delivered (see DeliverAction).
		want := strings.TrimSpace(s.restore)
		if v := strings.TrimSpace(dest); v != app.DestRestore {
			// The frame itself may carry the persisted destination: the client
			// sends it both as the "restore" handshake and as this value.
			want = v
		}
		if s.resumeScreen(want) {
			return true
		}
		return s.sendState(s.menuState())
	case strings.HasPrefix(dest, levelsPrefix):
		// The level map exists for the kana scripts and for the phrase course;
		// withScript only knows the scripts, so phrases are routed separately.
		if name := strings.TrimPrefix(dest, levelsPrefix); name == "phrases" {
			return s.showCourseLevels(s.phraseCourse())
		}
		return s.withScript(strings.TrimPrefix(dest, levelsPrefix), s.showLevels)
	case strings.HasPrefix(dest, levelPrefix):
		return s.selectLevel(strings.TrimPrefix(dest, levelPrefix))
	case strings.HasPrefix(dest, sectionPrefix):
		return s.openSection(strings.TrimPrefix(dest, sectionPrefix))
	case strings.HasPrefix(dest, listPrefix):
		return s.ifPhrases(strings.TrimPrefix(dest, listPrefix), s.showPhraseList)
	case strings.HasPrefix(dest, dictPrefix):
		return s.ifPhrases(strings.TrimPrefix(dest, dictPrefix), s.showPhraseDict)
	case strings.HasPrefix(dest, dialogPrefix):
		return s.ifPhrases(strings.TrimPrefix(dest, dialogPrefix), s.showDialogues)
	case strings.HasPrefix(dest, grammarPrefix):
		return s.ifPhrases(strings.TrimPrefix(dest, grammarPrefix), s.showGrammar)
	case strings.HasPrefix(dest, grammarReadPrefix):
		return s.markGrammarRead(strings.TrimPrefix(dest, grammarReadPrefix))
	case strings.HasPrefix(dest, dialogueKnowPrefix):
		return s.toggleDialogueKnown(strings.TrimPrefix(dest, dialogueKnowPrefix))
	case strings.HasPrefix(dest, tablePrefix):
		return s.withScript(strings.TrimPrefix(dest, tablePrefix), s.showKanaTable)
	case strings.HasPrefix(dest, drillPrefix):
		return s.openDrill(strings.TrimPrefix(dest, drillPrefix))
	default:
		return s.openDestination(dest)
	}
}

func (s *Session) withScript(name string, fn func(*scriptSpec) bool) bool {
	switch name {
	case "hiragana":
		return fn(&s.hiraScr)
	case "katakana":
		return fn(&s.kataScr)
	default:
		return s.sendState(s.menuState())
	}
}

func (s *Session) openSection(name string) bool {
	switch name {
	case "hiragana":
		return s.showSection(&s.hiraScr)
	case "katakana":
		return s.showSection(&s.kataScr)
	case "phrases":
		return s.showPhraseSection()
	default:
		return s.sendState(s.menuState())
	}
}

func (s *Session) ifPhrases(name string, fn func() bool) bool {
	if name == "phrases" {
		return fn()
	}
	return s.sendState(s.menuState())
}

func (s *Session) openDrill(name string) bool {
	switch name {
	case "hiragana":
		return s.startKanaQuiz(&s.hiraScr)
	case "katakana":
		return s.startKanaQuiz(&s.kataScr)
	case "phrases":
		return s.startPhrases()
	default:
		return s.sendState(s.menuState())
	}
}

func (s *Session) openDestination(dest string) bool {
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
// goodbye screen. The read loop keeps the socket open long enough to flush.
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
	return s.sendState(s.sectionState(sc))
}

// sectionState builds the kana hub view model without sending it, so a
// reloading tab can resume this screen (restoreView).
func (s *Session) sectionState(sc *scriptSpec) *State {
	title := "Учим хирагану"
	if sc.name == "katakana" {
		title = "Учим катакану"
	}
	return &State{
		View:     ViewMenu,
		Title:    title,
		Subtitle: "Таблица со звуками, уроки по рядам или тренажёр по всем символам",
		Back:     app.DestMainMenu,
		Menu: []MenuItem{
			{ID: tablePrefix + sc.name, Label: "Таблица", Hint: "Все знаки и их звучание", Icon: "table"},
			{ID: levelsPrefix + sc.name, Label: "Уроки", Hint: "Уровни по рядам гоудзюон", Icon: "pencil"},
			{ID: drillPrefix + sc.name, Label: "Тренажёр", Hint: "Все символы вперемешку", Icon: "play"},
		},
	}
}
