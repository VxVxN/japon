package app

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// progressFileName is the file where the hiragana learning progress (the set
// of kana the user already knows) is persisted between application runs. It
// lives in the user's OS configuration directory and is git-ignored by name.
const progressFileName = "japan_progress.json"

// ProgressData is the on-disk representation of the learning state.
type ProgressData struct {
	KnownHiragana []string `json:"known_hiragana"`
	// KnownKatakana lists the katakana kana the user already knows. They are
	// skipped in later runs of the katakana flow.
	KnownKatakana []string `json:"known_katakana"`
	// KnownPhrases lists the phrase keys (Japanese source sentences) the user
	// already confirmed they can translate. They are skipped in later runs of
	// the phrases flow.
	KnownPhrases []string `json:"known_phrases"`
	// KnownDialogues lists the titles of dialogues the user marked as learned.
	// They stay marked across sessions until the dialogue progress is reset.
	KnownDialogues []string `json:"known_dialogues,omitempty"`
	// CompletedLevelsHiragana / CompletedLevelsKatakana list the numbers of
	// exercise levels the user has finished in the level-based kana courses.
	// A level counts as completed once every kana it covers is known, so the
	// flags are derived from progress but stored explicitly to drive the
	// level map (unlocked / available / done).
	CompletedLevelsHiragana []int `json:"completed_levels_hiragana,omitempty"`
	CompletedLevelsKatakana []int `json:"completed_levels_katakana,omitempty"`
}

// completedField returns the pointer to the completed-level list of one script
// ("hiragana" or "katakana"), mirroring how knownField works for kana lists.
func (p *ProgressData) completedField(script string) *[]int {
	if script == "katakana" {
		return &p.CompletedLevelsKatakana
	}
	return &p.CompletedLevelsHiragana
}

// intSet converts a list to a set.
func intSet(list []int) map[int]bool {
	out := make(map[int]bool, len(list))
	for _, n := range list {
		out[n] = true
	}
	return out
}

// MarkLevelCompleted records that the given exercise level of a script was
// finished. Duplicate entries are ignored.
func (p *ProgressData) MarkLevelCompleted(script string, level int) {
	f := p.completedField(script)
	if intSet(*f)[level] {
		return
	}
	*f = append(*f, level)
}

// LevelCompleted reports whether the given exercise level of a script was
// marked as completed earlier.
func (p ProgressData) LevelCompleted(script string, level int) bool {
	return intSet(*p.completedField(script))[level]
}

// progressDir returns the directory used to store the progress file. Tests
// override os.UserConfigDir behavior by pointing HOME/XDG variables at a
// temporary directory, so the real implementation stays simple here.
func progressDir() (string, error) {
	return os.UserConfigDir()
}

// ProgressPath returns the full path of the progress file.
func ProgressPath() (string, error) {
	dir, err := progressDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "japan", progressFileName), nil
}

// LoadProgress reads the persisted progress. A missing or unreadable/corrupt
// file is treated as "no progress yet" so the app always starts cleanly.
func LoadProgress() ProgressData {
	path, err := ProgressPath()
	if err != nil {
		return ProgressData{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ProgressData{}
	}
	var p ProgressData
	if err := json.Unmarshal(raw, &p); err != nil {
		return ProgressData{}
	}
	return p
}

// SaveProgress atomically-ish writes the progress to disk, creating the
// containing directory if needed. Errors are returned to the caller which may
// choose to ignore them (losing progress must not crash the quiz).
func SaveProgress(p ProgressData) error {
	path, err := ProgressPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// ResetProgress deletes the persisted progress file. A missing file is not an
// error: after a reset there simply is no progress.
func ResetProgress() error {
	path, err := ProgressPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ResetHiraganaProgress clears only the saved hiragana state, keeping the
// known-katakana and known-phrases lists intact. A missing progress file is
// not an error.
func ResetHiraganaProgress() error {
	p := LoadProgress()
	p.KnownHiragana = nil
	return SaveProgress(p)
}

// ResetKatakanaProgress clears only the saved katakana state, keeping the
// known-hiragana and known-phrases lists intact. A missing progress file is
// not an error.
func ResetKatakanaProgress() error {
	p := LoadProgress()
	p.KnownKatakana = nil
	return SaveProgress(p)
}

// ResetPhrasesProgress clears only the saved phrases state, keeping the
// known-hiragana list intact. A missing progress file is not an error.
func ResetPhrasesProgress() error {
	p := LoadProgress()
	p.KnownPhrases = nil
	return SaveProgress(p)
}

// ResetDialoguesProgress clears only the saved dialogue marks, keeping kana
// and phrase progress intact. A missing progress file is not an error.
func ResetDialoguesProgress() error {
	p := LoadProgress()
	p.KnownDialogues = nil
	return SaveProgress(p)
}
