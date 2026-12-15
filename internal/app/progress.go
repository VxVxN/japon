package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

const progressFileName = "japan_progress.json"

// ProgressData is the on-disk learning state.
type ProgressData struct {
	KnownHiragana []string `json:"known_hiragana"`
	// KnownKatakana lists the katakana the user already knows.
	KnownKatakana []string `json:"known_katakana"`
	// KnownPhrases lists phrase keys (Japanese sentences) the user can translate.
	KnownPhrases []string `json:"known_phrases"`
	// KnownWords lists the dictionary words whose every phrase is learned. It
	// is derived from KnownPhrases and persisted so an older progress file
	// keeps its word marks; it is rebuilt whenever a phrase is marked learned.
	KnownWords []string `json:"known_words,omitempty"`
	// KnownDialogues lists titles the user marked as learned.
	KnownDialogues []string `json:"known_dialogues,omitempty"`
	// ReadTopics lists the ids of the grammar topics the user opened at least
	// once (see web/grammar.go). Grammar is reference material rather than a
	// drilled skill, so progress here means "was read", not "was answered".
	ReadTopics []string `json:"read_topics,omitempty"`
	// CompletedLevelsHiragana and CompletedLevelsKatakana are exercise levels
	// the user has finished. A study level is also implied by its known kana;
	// the explicit list is what marks a review test as passed.
	CompletedLevelsHiragana []int `json:"completed_levels_hiragana,omitempty"`
	CompletedLevelsKatakana []int `json:"completed_levels_katakana,omitempty"`
	// CompletedLevelsPhrases is the same list for the phrase level course:
	// study lessons are implied by their known phrases, the explicit numbers
	// mark the tests that were passed.
	CompletedLevelsPhrases []int `json:"completed_levels_phrases,omitempty"`
}

func (p *ProgressData) completedLevels(script string) *[]int {
	switch script {
	case "katakana":
		return &p.CompletedLevelsKatakana
	case "phrases":
		return &p.CompletedLevelsPhrases
	}
	return &p.CompletedLevelsHiragana
}

func intSet(list []int) map[int]bool {
	out := make(map[int]bool, len(list))
	for _, n := range list {
		out[n] = true
	}
	return out
}

// MarkLevelCompleted records that an exercise level of a script was finished.
// Every earlier level of the same script is marked as passed too: reaching and
// completing a level means everything before it was already cleared, so the
// user never has to replay skipped lessons or tests after jumping ahead.
// Duplicate entries are ignored.
func (p *ProgressData) MarkLevelCompleted(script string, level int) {
	p.markLevelUpTo(script, level)
}

// markLevelUpTo marks levels 1..level completed in ascending order, keeping the
// stored list sorted. It is idempotent and cheap: already-present numbers are
// skipped instead of duplicated.
func (p *ProgressData) markLevelUpTo(script string, level int) {
	f := p.completedLevels(script)
	have := intSet(*f)
	for n := 1; n <= level; n++ {
		if !have[n] {
			*f = append(*f, n)
		}
	}
	sort.Ints(*f)
}

// LevelCompleted reports whether an exercise level was marked finished.
func (p ProgressData) LevelCompleted(script string, level int) bool {
	return intSet(*p.completedLevels(script))[level]
}

// Clear drops one area of saved progress. For hiragana and katakana it also
// drops completed-level flags, so a reset reopens both lessons and tests.
// Unknown areas are left untouched.
func (p *ProgressData) Clear(area string) {
	switch area {
	case "hiragana":
		p.KnownHiragana = nil
		p.CompletedLevelsHiragana = nil
	case "katakana":
		p.KnownKatakana = nil
		p.CompletedLevelsKatakana = nil
	case "phrases":
		// Words are learned through phrases only, so a phrase reset drops
		// their marks together with the phrases. The level-course flags go
		// too, so both lessons and tests reopen.
		p.KnownPhrases = nil
		p.KnownWords = nil
		p.CompletedLevelsPhrases = nil
	case "dialogues":
		p.KnownDialogues = nil
	case "grammar":
		p.ReadTopics = nil
	}
}

// ProgressPath is the full path of the progress file under the user config dir.
func ProgressPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "japan", progressFileName), nil
}

// LoadProgress reads the persisted progress. A missing or corrupt file is
// treated as "no progress yet" so the app always starts.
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

// SaveProgress writes the progress atomically: the previous file stays intact
// until the new contents are fully on disk.
func SaveProgress(p ProgressData) error {
	path, err := ProgressPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "progress-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
