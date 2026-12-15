// Package app owns persisted learning progress and the navigation ids the
// web UI uses to move between screens.
package app

// App is the persistence boundary of a session. Tests replace the hooks
// with an in-memory store; the process uses LoadProgress and SaveProgress.
type App struct {
	LoadProgress func() ProgressData
	SaveProgress func(ProgressData) error
}

// New returns an App that reads and writes the user config file.
func New() *App {
	return &App{
		LoadProgress: LoadProgress,
		SaveProgress: SaveProgress,
	}
}

// Navigation destination names sent by the menus.
const (
	DestMainMenu       = "main"
	DestPhrases        = "phrases"
	DestHiragana       = "hiragana"
	DestKatakana       = "katakana"
	DestResetHiragana  = "reset-hiragana"
	DestResetKatakana  = "reset-katakana"
	DestResetPhrases   = "reset-phrases"
	DestResetDialogues = "reset-dialogues"
	DestQuit           = "quit"
	// DestRestore is sent by a reloading tab to ask the server to resume the
	// screen the client was on (persisted in sessionStorage) instead of the
	// main menu.
	DestRestore = "restore"
)
