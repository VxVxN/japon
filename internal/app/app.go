package app

import (
	"test/internal/kbd"
)

// App bundles all external dependencies of the interactive flows so they can
// be swapped out in unit tests.
type App struct {
	Listener kbd.Listener // source of key events

	// Progress persistence hooks; tests replace them with in-memory fakes.
	LoadProgress         func() ProgressData
	SaveProgress         func(ProgressData) error
	ResetProgress        func() error
	ResetHiragana        func() error
	ResetKatakana        func() error
	ResetPhrasesProgress func() error

	// answerSink, when set via setAnswerSink (see hiragana.go), receives a
	// pointer to the text of every Enter-terminated line read by ReadLine.
	answerSink **string

	// exitRequested mirrors the Exit hook: it is set to true right before
	// a.Exit(...) runs, so flows can stop their loops even though the test
	// fake for Exit returns instead of terminating the process.
	exitRequested bool
}

// New creates an App wired to the real terminal.
// the caller (see cmd/japan/main.go) to dispatch named destinations.
func New() *App {
	return &App{
		Listener:             kbd.Real{},
		LoadProgress:         LoadProgress,
		SaveProgress:         SaveProgress,
		ResetProgress:        ResetProgress,
		ResetHiragana:        ResetHiraganaProgress,
		ResetKatakana:        ResetKatakanaProgress,
		ResetPhrasesProgress: ResetPhrasesProgress,
	}
}

// Navigation destination names used by the menus.
const (
	DestMainMenu      = "main"
	DestPhrases       = "phrases"
	DestHiragana      = "hiragana"
	DestKatakana      = "katakana"
	DestResetHiragana = "reset-hiragana"
	DestResetKatakana = "reset-katakana"
	DestResetPhrases  = "reset-phrases"
	DestQuit          = "quit"
)
