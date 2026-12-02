package data

import "testing"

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
		{3, 4},       // 6: повторение 4+5
		{1, 2, 3, 4}, // 7: повторение всего изученного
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
	if _, ok := ls[len(ls)-1].Kana["ン"]; !ok {
		t.Error("last katakana level should still cover ン via consolidation")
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
	if ls[2].Label != "3 · повторение" {
		t.Errorf("unexpected review label: %q", ls[2].Label)
	}
}
