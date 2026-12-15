package web

import (
	"encoding/json"
	"strings"
)

// The web UI is a structured, graphical interface: the server owns all
// application state and sends the browser JSON "view models" describing what
// to render (menu cards, quiz questions, stats tables, confirmations). The
// browser never receives raw terminal text and replies with semantic actions
// ("select", "answer", "confirm") instead of emulated keystrokes.
//
// Server -> client frames: {"type":"state","state":State} | {"type":"closed"}
// Client -> server frames: {"type":"action","action":"select","value":"hiragana"}|
// {"type":"action","action":"answer","value":"ka"}|
// {"type":"action","action":"confirm","raw":true}

// Action names sent by the browser.
const (
	ActionSelect  = "select"  // value: destination name (see app.Dest*) or phrase choice
	ActionAnswer  = "answer"  // value: romaji answer for the current kana
	ActionConfirm = "confirm" // raw: true/false for a confirmation prompt
)

// View kinds rendered by the client.
const (
	ViewMenu       = "menu"
	ViewLevels     = "levels" // kana level picker
	ViewTable      = "table"  // full kana chart with a reading (sound) per sign
	ViewStudy      = "study"  // study phase: symbols and readings before the quiz
	ViewQuiz       = "quiz"
	ViewStats      = "stats"
	ViewDone       = "done"
	ViewNotice     = "notice"
	ViewPhraseList = "phrase-list" // every phrase, opened for translation and speech
	ViewDict       = "dict"        // unique words collected from the phrases
	ViewDialogues  = "dialogues"   // short scenes built from the phrase catalog
	ViewGrammar    = "grammar"     // theory topics of the phrase section
)

// State is the full snapshot of the session shown in the browser. Every
// interaction round ends with a fresh state frame, so the client simply
// renders whatever it receives.
type State struct {
	View       string        `json:"view"`
	Title      string        `json:"title,omitempty"`
	Subtitle   string        `json:"subtitle,omitempty"`
	Menu       []MenuItem    `json:"menu,omitempty"`
	Resets     []MenuItem    `json:"resets,omitempty"` // compact reset-progress buttons on the main menu
	Levels     *LevelList    `json:"levels,omitempty"` // level picker of a kana section
	Chart      *KanaChart    `json:"chart,omitempty"`  // textbook kana table (symbol + sound)
	Study      *StudyInfo    `json:"study,omitempty"`  // study phase: symbols + readings before the quiz
	Quiz       *Quiz         `json:"quiz,omitempty"`
	Stats      *Stats        `json:"stats,omitempty"`
	Done       *DoneInfo     `json:"done,omitempty"`
	Notice     *NoticeInfo   `json:"notice,omitempty"`
	PhraseList *PhraseList   `json:"phraseList,omitempty"`
	Dialogues  *DialogueList `json:"dialogues,omitempty"`
	Dict       *WordList     `json:"dict,omitempty"`
	Grammar    *GrammarList  `json:"grammar,omitempty"` // theory topics of the phrase section
	Progress   *ProgressInfo `json:"progress,omitempty"`
	Back       string        `json:"back,omitempty"` // select destination of the header back button
	// Resumed marks a state sent to a reloading tab as its restored screen.
	// It is internal bookkeeping (never serialized): sendState strips it
	// before caching/sending.
	Resumed bool `json:"-"`
}

// LevelCard is one exercise level of the kana level picker.
type LevelCard struct {
	Number   int    `json:"number"`
	Label    string `json:"label"`
	Review   bool   `json:"review,omitempty"`   // test over earlier levels
	NewCount int    `json:"newCount,omitempty"` // kana introduced by this level
	Known    int    `json:"known"`              // level kana already mastered
	Total    int    `json:"total"`              // level kana total
	Locked   bool   `json:"locked,omitempty"`   // an earlier level is not finished yet
	Done     bool   `json:"done,omitempty"`     // every level kana is known / level completed
}

// LevelList is the per-script level picker screen.
type LevelList struct {
	Section string      `json:"section"` // "hiragana" | "katakana"
	Levels  []LevelCard `json:"levels"`
}

// StudyCard is one symbol shown during the study phase.
type StudyCard struct {
	Symbol  string `json:"symbol"`
	Reading string `json:"reading"`
	IsNew   bool   `json:"isNew,omitempty"` // introduced by the current level
}

// StudyInfo describes the study phase of a level: the user first looks at
// every symbol and its reading (with audio), then starts the quiz.
type StudyInfo struct {
	Section    string      `json:"section"`
	Level      int         `json:"level"`
	LevelLabel string      `json:"levelLabel,omitempty"`
	Cards      []StudyCard `json:"cards"`
	Index      int         `json:"index"` // currently shown card (0-based)
}

// PhraseList is the reference catalog of every phrase, grouped by topic.
// The client reveals a translation and speaks the phrase when a row is opened.
type PhraseList struct {
	Groups []PhraseGroup `json:"groups"`
}

// PhraseGroup is one labeled block of the phrase catalog.
type PhraseGroup struct {
	Label string       `json:"label"`
	Items []PhraseItem `json:"items"`
}

// PhraseItem is one Japanese phrase and its translation. Notes carries the
// usage explanations of the dictionary words this phrase contains (see
// data.WordNotes), so opening a phrase reveals them together with the gloss.
type PhraseItem struct {
	Text        string   `json:"text"`
	Translation string   `json:"translation"`
	Notes       []string `json:"notes,omitempty"`
}

// DialogueList is the phrase-section scenes. Each line is a catalog phrase;
// the client reveals the translation and speaks the Japanese text.
type DialogueList struct {
	Dialogues []DialogueCard `json:"dialogues"`
}

// DialogueCard is one titled exchange.
type DialogueCard struct {
	Title string         `json:"title"`
	Lines []DialogueTurn `json:"lines"`
	Known bool           `json:"known,omitempty"` // the user marked this dialogue learned
}

// DialogueTurn is one speaker's line; Notes holds the explanations of the
// dictionary words used by the line.
type DialogueTurn struct {
	Speaker     string   `json:"speaker"`
	Text        string   `json:"text"`
	Translation string   `json:"translation"`
	Notes       []string `json:"notes,omitempty"`
}

// WordList is the dictionary of unique words gathered from the phrases.
type WordList struct {
	Words []WordItem `json:"words"`
	Total int        `json:"total"` // how many unique words the dictionary holds
}

// WordItem is one dictionary entry: the Japanese word and its gloss.
type WordItem struct {
	Text        string `json:"text"`
	Translation string `json:"translation"`
	Note        string `json:"note,omitempty"`  // optional usage explanation
	Known       bool   `json:"known,omitempty"` // every phrase containing it is learned
}

// GrammarList is the theory section of the phrase hub: one card per topic.
type GrammarList struct {
	Topics []GrammarCard `json:"topics"`
	Total  int           `json:"total"` // how many topics the section has
	Read   int           `json:"read"`  // how many of them were opened already
}

// GrammarCard is one topic rendered as an expandable lesson. Open tells the
// client to draw the card unfolded (the user is reading it right now); Read
// marks a topic that was opened before.
type GrammarCard struct {
	ID       string             `json:"id"`
	Title    string             `json:"title"`
	Subtitle string             `json:"subtitle,omitempty"`
	Summary  string             `json:"summary,omitempty"`
	Points   []GrammarSection   `json:"points,omitempty"`
	Examples []GrammarExampleVM `json:"examples,omitempty"`
	Tip      string             `json:"tip,omitempty"`
	Read     bool               `json:"read,omitempty"`
	Open     bool               `json:"open,omitempty"`
}

// GrammarSection is one heading of a topic with its explanation lines.
type GrammarSection struct {
	Heading string   `json:"heading"`
	Lines   []string `json:"lines"`
}

// GrammarExampleVM is one demonstration sentence of a topic. Its translation
// comes from the phrase tables when the example is itself a catalog phrase, so
// the gloss always matches the trainer (see grammarTranslation).
type GrammarExampleVM struct {
	Text        string `json:"text"`
	Translation string `json:"translation"`
	Note        string `json:"note,omitempty"`
}

// MenuItem is one card of a menu (the main menu or a section menu).
type MenuItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
	Icon  string `json:"icon"`
	Style string `json:"style,omitempty"` // "" | "danger"
}

// KanaChart is the textbook table of one script: five vowel columns and one
// row per consonant series. Each filled cell is a sign plus the reading that
// is its sound; the client plays that sound when the cell is pressed.
type KanaChart struct {
	Section string     `json:"section"` // "hiragana" | "katakana"
	Columns []string   `json:"columns"` // vowel headings: a i u e o
	Rows    []ChartRow `json:"rows"`
}

// ChartRow is one consonant row of KanaChart.
type ChartRow struct {
	Label string      `json:"label"` // reading of the row's first sign ("ka", "ga", …)
	Cells []ChartCell `json:"cells"`
}

// ChartCell is one sign of the chart. An empty Symbol is a gap in the row.
type ChartCell struct {
	Symbol  string `json:"symbol,omitempty"`
	Reading string `json:"reading,omitempty"`
}

// Quiz is the current question of a learning flow.
type Quiz struct {
	Kind        string         `json:"kind"` // "kana" | "phrase"
	Prompt      string         `json:"prompt"`
	Translation string         `json:"translation,omitempty"` // revealed on request / after answer
	Notes       []string       `json:"notes,omitempty"`       // word explanations of a phrase prompt
	Input       bool           `json:"input"`                 // show the answer form
	Hint        string         `json:"hint,omitempty"`
	Retry       bool           `json:"retry,omitempty"`   // previously wrong / unknown
	Correct     *bool          `json:"correct,omitempty"` // set on the kana feedback screen
	Section     string         `json:"section,omitempty"` // learning section id (for the reset button)
	Table       []KanaTableRow `json:"table,omitempty"`   // full alphabet shown next to the kana exercise
}

// KanaTableRow is one row of the alphabet table sent with a kana quiz state.
type KanaTableRow struct {
	Cells []StatItem `json:"cells"`
}

// StatItem is one "symbol — reading" row of a statistics group.
type StatItem struct {
	Symbol  string `json:"symbol"`
	Reading string `json:"reading"`
}

// Stats is the result screen of a kana quiz.
type Stats struct {
	Correct int        `json:"correct"`
	Total   int        `json:"total"`
	Known   []StatItem `json:"known,omitempty"`
	Rest    []StatItem `json:"rest,omitempty"`
}

// DoneInfo reports that a learning run finished: either the whole data set has
// been learned, the session ended, or one exercise level was completed. The
// level fields (LevelDone / NextOpen / Section / Level) are only set on the
// level-course result screen and drive the "next level" action there.
type DoneInfo struct {
	Message   string `json:"message"`
	LevelDone bool   `json:"levelDone,omitempty"` // the finished level is fully learned
	NextOpen  bool   `json:"nextOpen,omitempty"`  // the next level may be started now
	Section   string `json:"section,omitempty"`   // script of the finished level course
	Level     int    `json:"level,omitempty"`     // number of the finished level
}

// NoticeInfo is an informational screen (reset confirmation / error).
type NoticeInfo struct {
	Message string `json:"message"`
	Confirm bool   `json:"confirm"` // ask yes/no instead of just showing text
}

// ProgressInfo carries the persisted learning totals for the sidebar.
type ProgressInfo struct {
	HiraganaKnown  int `json:"hiraganaKnown"`
	HiraganaTotal  int `json:"hiraganaTotal"`
	KatakanaKnown  int `json:"katakanaKnown"`
	KatakanaTotal  int `json:"katakanaTotal"`
	PhrasesKnown   int `json:"phrasesKnown"`
	PhrasesTotal   int `json:"phrasesTotal"`
	DialoguesKnown int `json:"dialoguesKnown"`
	DialoguesTotal int `json:"dialoguesTotal"`
	GrammarRead    int `json:"grammarRead"`
	GrammarTotal   int `json:"grammarTotal"`
}

// action is one decoded browser action.
type action struct {
	kind      string
	value     string
	confirmed bool // ActionConfirm payload
}

// decodeAction parses an incoming message; ok is false for malformed input.
func decodeAction(m wsMessage) (action, bool) {
	if m.Type != "action" || m.Action == "" {
		return action{}, false
	}
	switch m.Action {
	case ActionSelect:
		return action{kind: ActionSelect, value: strings.TrimSpace(m.Value)}, true
	case ActionAnswer:
		return action{kind: ActionAnswer, value: m.Value}, true
	case ActionConfirm:
		var b bool
		if len(m.Raw) > 0 {
			_ = json.Unmarshal(m.Raw, &b)
		}
		return action{kind: ActionConfirm, confirmed: b}, true
	}
	return action{}, false
}
