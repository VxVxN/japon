package web

import (
	"fmt"

	"japan/internal/app"
)

func (s *Session) startReset(label, detail string, sc *scriptSpec) bool {
	s.stopQuiz()
	script := "phrases"
	if sc != nil {
		script = sc.name
	}
	s.pendingReset = &resetTarget{label: label, script: script}
	s.awaiting = awaitConfirm
	return s.sendState(&State{
		View:   ViewNotice,
		Title:  "Сброс прогресса",
		Back:   app.DestMainMenu,
		Notice: &NoticeInfo{Message: "Прогресс по разделу «" + label + "» будет удалён: " + detail, Confirm: true},
	})
}

func (s *Session) startResetDialogues() bool {
	s.stopQuiz()
	s.pendingReset = &resetTarget{label: "Диалоги", script: "dialogues"}
	s.awaiting = awaitConfirm
	return s.sendState(&State{
		View:   ViewNotice,
		Title:  "Сброс прогресса",
		Back:   app.DestMainMenu,
		Notice: &NoticeInfo{Message: "Прогресс по разделу «Диалоги» будет удалён: все отмеченные диалоги снова станут невыученными.", Confirm: true},
	})
}

func (s *Session) handleConfirm(yes bool) bool {
	if s.awaiting != awaitConfirm || s.pendingReset == nil {
		return true
	}
	script := s.pendingReset.script
	s.stopQuiz()

	if !yes {
		return s.sendState(s.menuState())
	}
	p := s.app.LoadProgress()
	p.Clear(script)
	if err := s.app.SaveProgress(p); err != nil {
		return s.sendState(&State{
			View:   ViewNotice,
			Title:  "Ошибка",
			Back:   app.DestMainMenu,
			Notice: &NoticeInfo{Message: fmt.Sprintf("Не удалось сбросить прогресс: %v", err)},
		})
	}
	s.retryPool = map[string]bool{}
	return s.sendState(s.menuState())
}
