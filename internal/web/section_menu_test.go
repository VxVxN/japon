package web

import (
	"testing"
	"unicode"

	"test/internal/data"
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
	if got["drill:phrases"] != "Тренажёр" || got["list:phrases"] != "Список фраз" || got["dict:phrases"] != "Словарь" {
		t.Fatalf("phrases menu = %+v", st.Menu)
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
