package web

import (
	"testing"
	"unicode"

	"japan/internal/data"
)

// TestKanaSectionMenu checks the hub that opens from "Учим хирагану" /
// "Учим катакану": a menu of the chart, the lessons and the full-script
// trainer, plus a chart that carries every sign with its reading.
func TestKanaSectionMenu(t *testing.T) {
	s, f, _ := newTestSession(t)

	if !s.handleSelect("section:hiragana") {
		t.Fatal("open hiragana section failed")
	}
	st := lastState(t, f)
	if st.View != ViewMenu || st.Back != "main" {
		t.Fatalf("expected section menu, got view %q back %q", st.View, st.Back)
	}
	got := map[string]string{}
	for _, it := range st.Menu {
		got[it.ID] = it.Label
	}
	for _, id := range []string{"table:hiragana", "levels:hiragana", "drill:hiragana"} {
		if got[id] == "" {
			t.Fatalf("section menu missing %s, got %+v", id, st.Menu)
		}
	}

	if !s.handleSelect("table:hiragana") {
		t.Fatal("open hiragana table failed")
	}
	st = lastState(t, f)
	if st.View != ViewTable || st.Chart == nil || st.Chart.Section != "hiragana" {
		t.Fatalf("expected hiragana chart, got %+v", st)
	}
	if st.Back != "section:hiragana" {
		t.Fatalf("table back = %q", st.Back)
	}
	if len(st.Chart.Columns) != 5 {
		t.Fatalf("expected 5 vowel columns, got %v", st.Chart.Columns)
	}
	seen := chartSymbols(t, st.Chart)
	if len(seen) != len(data.Hiragana) {
		t.Fatalf("chart has %d signs, table has %d", len(seen), len(data.Hiragana))
	}
	for k, reading := range data.Hiragana {
		if seen[k] != reading {
			t.Errorf("hiragana %s: chart reading %q, want %q", k, seen[k], reading)
		}
	}

	if !s.handleSelect("table:katakana") {
		t.Fatal("open katakana table failed")
	}
	st = lastState(t, f)
	if st.Chart == nil || st.Chart.Section != "katakana" {
		t.Fatalf("expected katakana chart, got %+v", st.Chart)
	}
	for sym, reading := range chartSymbols(t, st.Chart) {
		r := []rune(sym)
		if len(r) != 1 || !unicode.In(r[0], unicode.Katakana) {
			t.Errorf("katakana chart contains non-katakana %q", sym)
		}
		if data.Katakana[sym] != reading {
			t.Errorf("katakana %s: chart reading %q, want %q", sym, reading, data.Katakana[sym])
		}
	}

	if !s.handleSelect("drill:hiragana") {
		t.Fatal("start trainer failed")
	}
	q := lastQuiz(t, f)
	if q.Kind != "kana" || q.Prompt == "" || data.Hiragana[q.Prompt] == "" {
		t.Fatalf("trainer did not ask a hiragana sign: %+v", q)
	}
	if st = lastState(t, f); st.Back != "section:hiragana" {
		t.Fatalf("trainer back = %q", st.Back)
	}

	if !s.handleSelect("levels:katakana") {
		t.Fatal("open lessons failed")
	}
	if st = lastState(t, f); st.View != ViewLevels || st.Back != "section:katakana" {
		t.Fatalf("lessons view = %q back = %q", st.View, st.Back)
	}
}

// TestPhraseSectionMenu checks the hub opened from "Учим фразы": the trainer
// keeps the existing phrase quiz, and the list carries every phrase with its
// translation.
func TestPhraseSectionMenu(t *testing.T) {
	s, f, _ := newTestSession(t)

	if !s.handleSelect("section:phrases") {
		t.Fatal("open phrases section failed")
	}
	st := lastState(t, f)
	if st.View != ViewMenu || st.Back != "main" || st.Title != "Учим фразы" {
		t.Fatalf("expected phrases menu, got view %q back %q title %q", st.View, st.Back, st.Title)
	}
	got := map[string]string{}
	for _, it := range st.Menu {
		got[it.ID] = it.Label
		if it.ID == "dict:phrases" && it.Hint != wordCountLabel(len(data.PhraseDictionary())) {
			t.Fatalf("dictionary hint = %q", it.Hint)
		}
	}
	if got["levels:phrases"] != "Уроки" || got["drill:phrases"] != "Тренажёр" || got["list:phrases"] != "Список фраз" || got["dialogues:phrases"] != "Диалоги" || got["dict:phrases"] != "Словарь" {
		t.Fatalf("phrases menu = %+v", st.Menu)
	}
	if st.Menu[3].Hint != dialogueCountLabel(len(data.Dialogues())) {
		t.Fatalf("dialogue hint = %q", st.Menu[3].Hint)
	}

	// The phrase hub exposes the level course: opening "Уроки" must render
	// the catalog schedule (study lessons and tests), not the kana one.
	if !s.handleSelect("levels:phrases") {
		t.Fatal("open phrase lessons failed")
	}
	st = lastState(t, f)
	if st.View != ViewLevels || st.Levels == nil || st.Levels.Section != "phrases" {
		t.Fatalf("phrase lessons view = %+v", st)
	}
	if st.Back != "section:phrases" {
		t.Fatalf("phrase lessons back = %q", st.Back)
	}
	if len(st.Levels.Levels) != len(data.PhraseLevels()) {
		t.Fatalf("phrase lessons = %d cards, schedule has %d levels", len(st.Levels.Levels), len(data.PhraseLevels()))
	}
	first := st.Levels.Levels[0]
	if first.Number != 1 || first.Locked || first.Review || first.NewCount == 0 {
		t.Fatalf("first phrase lesson = %+v", first)
	}

	if !s.handleSelect("list:phrases") {
		t.Fatal("open phrase list failed")
	}
	st = lastState(t, f)
	if st.View != ViewPhraseList || st.PhraseList == nil || st.Back != "section:phrases" {
		t.Fatalf("expected phrase list, got view %q back %q", st.View, st.Back)
	}
	seen := map[string]string{}
	for _, g := range st.PhraseList.Groups {
		if g.Label == "" || len(g.Items) == 0 {
			t.Fatalf("empty phrase group %+v", g)
		}
		for _, it := range g.Items {
			if _, dup := seen[it.Text]; dup {
				t.Errorf("phrase listed twice: %s", it.Text)
			}
			seen[it.Text] = it.Translation
		}
	}
	want := data.AllPhrases()
	if len(seen) != len(want) {
		t.Fatalf("list has %d phrases, catalog has %d", len(seen), len(want))
	}
	for text, translation := range want {
		if seen[text] != translation {
			t.Errorf("phrase %s: translation %q, want %q", text, seen[text], translation)
		}
	}

	if !s.handleSelect("dict:phrases") {
		t.Fatal("open phrase dictionary failed")
	}
	st = lastState(t, f)
	if st.View != ViewDict || st.Dict == nil || st.Back != "section:phrases" {
		t.Fatalf("expected phrase dictionary, got view %q back %q", st.View, st.Back)
	}
	if st.Dict.Total != len(st.Dict.Words) || st.Dict.Total == 0 {
		t.Fatalf("dictionary counter = %d, words = %d", st.Dict.Total, len(st.Dict.Words))
	}
	dictSeen := map[string]string{}
	for _, w := range st.Dict.Words {
		if _, dup := dictSeen[w.Text]; dup {
			t.Errorf("word listed twice: %s", w.Text)
		}
		dictSeen[w.Text] = w.Translation
	}
	for phrase := range data.AllPhrases() {
		words, rest := data.TokenizePhrase(phrase)
		if rest != "" {
			t.Fatalf("phrase %q left uncovered text %q", phrase, rest)
		}
		for _, w := range words {
			if dictSeen[w] == "" {
				t.Errorf("phrase %q word %q missing from dictionary", phrase, w)
			}
		}
	}
	wantWords := data.PhraseDictionary()
	if len(dictSeen) != len(wantWords) {
		t.Fatalf("dictionary has %d words, catalog has %d", len(dictSeen), len(wantWords))
	}
	for _, w := range wantWords {
		if dictSeen[w.Text] != w.Translation {
			t.Errorf("word %s: translation %q, want %q", w.Text, dictSeen[w.Text], w.Translation)
		}
	}

	if !s.handleSelect("dialogues:phrases") {
		t.Fatal("open dialogues failed")
	}
	st = lastState(t, f)
	if st.View != ViewDialogues || st.Dialogues == nil || st.Back != "section:phrases" {
		t.Fatalf("expected dialogues, got view %q back %q", st.View, st.Back)
	}
	wantDialogues := data.Dialogues()
	if len(st.Dialogues.Dialogues) != len(wantDialogues) {
		t.Fatalf("screen has %d dialogues, catalog has %d", len(st.Dialogues.Dialogues), len(wantDialogues))
	}
	catalog := data.AllPhrases()
	for i, d := range st.Dialogues.Dialogues {
		want := wantDialogues[i]
		if d.Title != want.Title || len(d.Lines) != len(want.Lines) {
			t.Fatalf("dialogue %d = %q (%d lines), want %q (%d lines)", i, d.Title, len(d.Lines), want.Title, len(want.Lines))
		}
		for j, ln := range d.Lines {
			if ln.Speaker != want.Lines[j].Speaker || ln.Text != want.Lines[j].Text {
				t.Errorf("dialogue %q line %d = %s %q, want %s %q", d.Title, j, ln.Speaker, ln.Text, want.Lines[j].Speaker, want.Lines[j].Text)
			}
			if ln.Translation != catalog[ln.Text] || ln.Translation == "" {
				t.Errorf("dialogue %q line %q translation %q", d.Title, ln.Text, ln.Translation)
			}
		}
	}

	if !s.handleSelect("drill:phrases") {
		t.Fatal("start phrase trainer failed")
	}
	q := lastQuiz(t, f)
	if q.Kind != "phrase" || q.Prompt == "" || data.AllPhrases()[q.Prompt] == "" {
		t.Fatalf("trainer did not ask a phrase: %+v", q)
	}
	if st = lastState(t, f); st.Back != "section:phrases" {
		t.Fatalf("trainer back = %q", st.Back)
	}
}

func TestDialogueProgress(t *testing.T) {
	s, f, p := newTestSession(t)
	p.KnownPhrases = []string{"こんにちは。"}

	if !s.handleSelect("dialogues:phrases") {
		t.Fatal("open dialogues failed")
	}
	st := lastState(t, f)
	total := len(data.Dialogues())
	if st.Progress == nil || st.Progress.DialoguesKnown != 0 || st.Progress.DialoguesTotal != total {
		t.Fatalf("progress = %+v, want 0/%d", st.Progress, total)
	}
	for _, d := range st.Dialogues.Dialogues {
		if d.Known {
			t.Fatalf("dialogue %q starts known", d.Title)
		}
	}

	title := data.Dialogues()[0].Title
	if !s.handleSelect("dialogue-know:" + title) {
		t.Fatal("mark dialogue failed")
	}
	st = lastState(t, f)
	if st.View != ViewDialogues || st.Progress.DialoguesKnown != 1 || !st.Dialogues.Dialogues[0].Known {
		t.Fatalf("after mark: view %q known %d card %+v", st.View, st.Progress.DialoguesKnown, st.Dialogues.Dialogues[0])
	}
	if len(p.KnownDialogues) != 1 || p.KnownDialogues[0] != title {
		t.Fatalf("saved dialogues = %v", p.KnownDialogues)
	}

	if !s.handleSelect("dialogue-know:" + title) {
		t.Fatal("unmark dialogue failed")
	}
	st = lastState(t, f)
	if st.Progress.DialoguesKnown != 0 || st.Dialogues.Dialogues[0].Known {
		t.Fatalf("after unmark: known %d card %v", st.Progress.DialoguesKnown, st.Dialogues.Dialogues[0].Known)
	}

	if !s.handleSelect("dialogue-know:нет такого") {
		t.Fatal("unknown title should be ignored")
	}
	if len(p.KnownDialogues) != 0 {
		t.Fatalf("unknown title was stored: %v", p.KnownDialogues)
	}

	if !s.handleSelect("dialogue-know:" + title) {
		t.Fatal("mark again failed")
	}
	if !s.handleSelect("main") {
		t.Fatal("menu failed")
	}
	st = lastState(t, f)
	if st.Progress.DialoguesKnown != 1 {
		t.Fatalf("menu progress known = %d", st.Progress.DialoguesKnown)
	}
	var saw bool
	for _, it := range st.Resets {
		if it.ID == "reset-dialogues" && it.Label == "Диалоги" {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("reset menu = %+v", st.Resets)
	}

	if !s.handleSelect("reset-dialogues") {
		t.Fatal("reset dialogues failed")
	}
	st = lastState(t, f)
	if st.View != ViewNotice || st.Notice == nil || !st.Notice.Confirm {
		t.Fatalf("expected confirm, got view %q notice %+v", st.View, st.Notice)
	}
	if !s.handleConfirm(true) {
		t.Fatal("confirm reset failed")
	}
	st = lastState(t, f)
	if st.Progress.DialoguesKnown != 0 || len(p.KnownDialogues) != 0 {
		t.Fatalf("after reset known %d saved %v", st.Progress.DialoguesKnown, p.KnownDialogues)
	}
	if len(p.KnownPhrases) != 1 || p.KnownPhrases[0] != "こんにちは。" {
		t.Fatalf("phrase progress was cleared: %v", p.KnownPhrases)
	}
}

func TestKanaResetClearsLessonsAndLeavesTheOtherScript(t *testing.T) {
	s, f, p := newTestSession(t)
	p.KnownHiragana = []string{"あ"}
	p.CompletedLevelsHiragana = []int{1, 3}
	p.KnownKatakana = []string{"ア"}
	p.CompletedLevelsKatakana = []int{2}
	p.KnownPhrases = []string{"こんにちは。"}

	if !s.handleSelect("reset-hiragana") || !s.handleConfirm(true) {
		t.Fatal("hiragana reset failed")
	}
	st := lastState(t, f)
	if st.View != ViewMenu || st.Progress == nil || st.Progress.HiraganaKnown != 0 {
		t.Fatalf("after reset: view %s progress %+v", st.View, st.Progress)
	}
	if p.KnownHiragana != nil || p.CompletedLevelsHiragana != nil {
		t.Fatalf("hiragana remains: %+v", *p)
	}
	if len(p.KnownKatakana) != 1 || len(p.CompletedLevelsKatakana) != 1 || st.Progress.KatakanaKnown != 1 {
		t.Fatalf("katakana was cleared: saved %+v sidebar %+v", *p, st.Progress)
	}
	if len(p.KnownPhrases) != 1 {
		t.Fatalf("phrases were cleared: %v", p.KnownPhrases)
	}

	if !s.handleSelect("reset-phrases") || !s.handleConfirm(false) {
		t.Fatal("declined phrase reset failed")
	}
	if len(p.KnownPhrases) != 1 {
		t.Fatalf("declined reset cleared phrases: %v", p.KnownPhrases)
	}
}

func chartSymbols(t *testing.T, chart *KanaChart) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, row := range chart.Rows {
		if len(row.Cells) != 5 {
			t.Fatalf("row %q has %d cells, want 5", row.Label, len(row.Cells))
		}
		for _, c := range row.Cells {
			if c.Symbol == "" {
				continue
			}
			if _, dup := out[c.Symbol]; dup {
				t.Errorf("sign %s listed twice", c.Symbol)
			}
			out[c.Symbol] = c.Reading
		}
	}
	return out
}
