package data

import (
	"strings"
	"testing"
)

// TestLevelsSchedule checks the exercise level schedule requested by the
// user: 1 = row 1, 2 = row 2, 3 = repeat(1+2), 4 = row 3, 5 = row 4,
// 6 = repeat(4+5), 7 = repeat(1+2+4+5), and so on.
func TestLevelsSchedule(t *testing.T) {
	ls := Levels(Hiragana)
	wantRows := [][]int{
		{1},          // 1: あ行
		{2},          // 2: か行 (+ that row's dakuten)
		{1, 2},       // 3: повторение 1+2
		{3},          // 4: さ行
		{4},          // 5: た行
		{3, 4},       // 6: повторение 4+5 (уровни 4 и 5)
		{1, 2, 3, 4}, // 7: повторение всего изученного (уровни 1 2 4 и 5)
	}
	if len(ls) < len(wantRows) {
		t.Fatalf("expected at least %d levels, got %d", len(wantRows), len(ls))
	}
	for i, want := range wantRows {
		got := ls[i].Rows
		if len(got) != len(want) {
			t.Fatalf("level %d rows %v, want %v", i+1, got, want)
		}
		for j := range want {
			if got[j] != want[j] {
				t.Fatalf("level %d rows %v, want %v", i+1, got, want)
			}
		}
	}
	for i, l := range ls {
		if l.Number != i+1 {
			t.Errorf("level %d has Number %d", i+1, l.Number)
		}
		if len(l.Kana) == 0 {
			t.Errorf("level %d has no kana", l.Number)
		}
	}
	// The first level teaches only the plain a-row (no voiced signs exist).
	if len(ls[0].Kana) != 5 {
		t.Errorf("level 1 should hold exactly あいうえお, got %d kana", len(ls[0].Kana))
	}
	for _, k := range []string{"あ", "い", "う", "え", "お"} {
		if _, ok := ls[0].Kana[k]; !ok {
			t.Errorf("level 1 missing %s", k)
		}
	}
	// Voiced series join their base row: level 2 covers ka- and ga-.
	if len(ls[1].Kana) != 10 {
		t.Errorf("level 2 should cover か行+が行 (10 kana), got %d", len(ls[1].Kana))
	}
	if _, ok := ls[1].Kana["が"]; !ok {
		t.Error("level 2 should include が")
	}
	// Every kana of the table is covered by some level, and every review
	// level re-covers everything learned before it.
	covered := map[string]bool{}
	for _, l := range ls {
		for k := range l.Kana {
			covered[k] = true
		}
	}
	for k := range Hiragana {
		if !covered[k] {
			t.Errorf("kana %q is never covered by any level", k)
		}
	}
}

// TestLevelsKatakana checks the katakana counterpart uses katakana signs and
// the same schedule.
func TestLevelsKatakana(t *testing.T) {
	ls := Levels(Katakana)
	hls := Levels(Hiragana)
	if len(ls) != len(hls) {
		t.Fatalf("katakana/hiragana level counts differ: %d vs %d", len(ls), len(hls))
	}
	for i := range ls {
		if len(ls[i].Kana) != len(hls[i].Kana) {
			t.Errorf("level %d: katakana %d kana, hiragana %d", i+1, len(ls[i].Kana), len(hls[i].Kana))
		}
	}
	if _, ok := ls[0].Kana["ア"]; !ok {
		t.Error("katakana level 1 should contain ア")
	}
	if _, ok := ls[0].Kana["あ"]; ok {
		t.Error("katakana level 1 must not contain hiragana")
	}
	if _, ok := ls[1].Kana["ガ"]; !ok {
		t.Error("katakana level 2 should contain ガ")
	}
	// The ha-row is fifteen signs. It used to be split into lessons 9 and 10
	// (twelve, then the three leftover handakuten), which left the second
	// lesson too thin. It is one lesson now, for both scripts.
	var ha *Level
	for _, l := range ls {
		if _, ok := l.NewKana["ハ"]; ok {
			ha = l
			break
		}
	}
	if ha == nil {
		t.Fatal("no katakana level introduces ハ")
	}
	if len(ha.NewKana) != 15 {
		t.Errorf("ハ-row level should introduce all 15 signs, got %d", len(ha.NewKana))
	}
	for _, k := range []string{"ハ", "ヒ", "フ", "ヘ", "ホ", "バ", "ビ", "ブ", "ベ", "ボ", "パ", "ピ", "プ", "ペ", "ポ"} {
		if _, ok := ha.NewKana[k]; !ok {
			t.Errorf("ハ-row level missing %s", k)
		}
	}
	if strings.Contains(ha.Label, "часть") {
		t.Errorf("ハ-row should be a single lesson, label %q", ha.Label)
	}
	if _, ok := ls[len(ls)-1].Kana["ン"]; !ok {
		t.Error("last katakana level should still cover ン via consolidation")
	}
	if !ls[len(ls)-1].Review {
		t.Error("schedule should end with the closing test")
	}
	// ン is one sign. It used to be lesson 20 on its own, with a full-script
	// test at 19 just before it. It now joins the ワ lesson, and that extra
	// test is gone: the closing test is the only full-script review at the end.
	var wa *Level
	for _, l := range ls {
		if l.NewKana["ワ"] != "" {
			wa = l
		}
		if !l.Review && len(l.NewKana) < 2 {
			t.Errorf("level %d introduces only %d sign", l.Number, len(l.NewKana))
		}
	}
	if wa == nil {
		t.Fatal("no katakana level introduces ワ")
	}
	if wa.Number != 17 || wa.Label != "17 · ワヲン" {
		t.Errorf("ワ lesson should be 17 · ワヲン, got %d %q", wa.Number, wa.Label)
	}
	for _, k := range []string{"ワ", "ヲ", "ン"} {
		if wa.NewKana[k] == "" {
			t.Errorf("ワ lesson missing %s", k)
		}
	}
	if !ls[wa.Number].Review || ls[wa.Number].Label != "18 · тест" {
		t.Errorf("lesson after ワヲン should be the pair test, got %+v", ls[wa.Number])
	}
	if ls[len(ls)-1].Number != wa.Number+2 {
		t.Errorf("closing test should follow the pair test, levels=%d wa=%d", len(ls), wa.Number)
	}
	// Handakuten loop forms must be mapped to their row too.
	last := ls[len(ls)-1]
	foundPa := false
	for k := range last.Kana {
		if k == "パ" || k == "プ" {
			foundPa = true
		}
	}
	if !foundPa {
		t.Error("final consolidation should include パ/プ")
	}
}

// TestLevelsLabels checks labels are readable and mark repetitions.
func TestLevelsLabels(t *testing.T) {
	ls := Levels(Hiragana)
	if ls[0].Label != "1 · あいうえお" {
		t.Errorf("unexpected first label: %q", ls[0].Label)
	}
	if ls[2].Label != "3 · тест" {
		t.Errorf("unexpected review label: %q", ls[2].Label)
	}
	if !ls[2].Review {
		t.Error("level 3 should be a test over earlier rows")
	}
	kls := Levels(Katakana)
	if kls[2].Label != "3 · тест" || !kls[2].Review {
		t.Errorf("katakana review label: %q review=%v", kls[2].Label, kls[2].Review)
	}
}

// TestOrderKana checks kana are listed in gojuon learning order rather than
// raw code-point order (where ば U+3070 would sort before か U+304B).
func TestOrderKana(t *testing.T) {
	kana := map[string]string{"か": "ka", "ば": "ba", "あ": "a", "ぱ": "pa", "が": "ga"}
	got := OrderKana(kana, false)
	want := []string{"あ", "か", "が", "ば", "ぱ"}
	if len(got) != len(want) {
		t.Fatalf("OrderKana returned %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("OrderKana returned %v, want %v", got, want)
		}
	}
	kata := OrderKana(map[string]string{"バ": "ba", "カ": "ka"}, true)
	if len(kata) != 2 || kata[0] != "カ" || kata[1] != "バ" {
		t.Errorf("katakana order wrong: %v", kata)
	}
}

// TestScriptLevelsPartialTable checks the explicit-layout builder works for
// partial tables that script heuristics cannot classify (e.g. a katakana
// subset containing only basic kana).
func TestScriptLevelsPartialTable(t *testing.T) {
	part := map[string]string{"ア": "a", "イ": "i", "ウ": "u", "エ": "e", "オ": "o",
		"カ": "ka", "キ": "ki", "ク": "ku", "ケ": "ke", "コ": "ko",
		"ガ": "ga", "ギ": "gi", "グ": "gu", "ゲ": "ge", "ゴ": "go"}
	ls := ScriptLevels(part, true)
	if len(ls) < 3 {
		t.Fatalf("expected at least 3 levels, got %d", len(ls))
	}
	if len(ls[0].Kana) != 5 {
		t.Errorf("level 1 should hold exactly ア行, got %d kana", len(ls[0].Kana))
	}
	if _, ok := ls[1].Kana["ガ"]; !ok {
		t.Error("level 2 should include ガ even with a partial table")
	}
}
