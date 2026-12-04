package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	in := ProgressData{
		KnownHiragana:           []string{"あ"},
		KnownKatakana:           []string{"ア"},
		KnownPhrases:            []string{"こんにちは。"},
		KnownDialogues:          []string{"Знакомство"},
		CompletedLevelsHiragana: []int{1, 3},
		CompletedLevelsKatakana: []int{2},
	}
	if err := SaveProgress(in); err != nil {
		t.Fatal(err)
	}
	got := LoadProgress()
	if len(got.KnownHiragana) != 1 || got.KnownHiragana[0] != "あ" {
		t.Fatalf("hiragana = %v", got.KnownHiragana)
	}
	if !got.LevelCompleted("hiragana", 1) || !got.LevelCompleted("hiragana", 3) {
		t.Fatalf("hiragana levels = %v", got.CompletedLevelsHiragana)
	}
	if !got.LevelCompleted("katakana", 2) {
		t.Fatalf("katakana levels = %v", got.CompletedLevelsKatakana)
	}

	path, err := ProgressPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != filepath.Join(dir, "japan") {
		t.Fatalf("path = %s", path)
	}
}

func TestLoadMissingOrCorrupt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := LoadProgress(); len(got.KnownHiragana) != 0 {
		t.Fatalf("missing file: %+v", got)
	}

	path, err := ProgressPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadProgress(); len(got.KnownHiragana) != 0 || len(got.KnownPhrases) != 0 {
		t.Fatalf("corrupt file: %+v", got)
	}
}

func TestClearKeepsOtherAreas(t *testing.T) {
	p := ProgressData{
		KnownHiragana:           []string{"あ"},
		KnownKatakana:           []string{"ア"},
		KnownPhrases:            []string{"こんにちは。"},
		KnownDialogues:          []string{"Утро"},
		CompletedLevelsHiragana: []int{1},
		CompletedLevelsKatakana: []int{4},
	}
	p.Clear("hiragana")
	if p.KnownHiragana != nil || p.CompletedLevelsHiragana != nil {
		t.Fatalf("hiragana not cleared: %+v", p)
	}
	if len(p.KnownKatakana) != 1 || !p.LevelCompleted("katakana", 4) {
		t.Fatalf("katakana touched: %+v", p)
	}
	if len(p.KnownPhrases) != 1 || len(p.KnownDialogues) != 1 {
		t.Fatalf("phrases or dialogues touched: %+v", p)
	}

	p.Clear("phrases")
	if p.KnownPhrases != nil || len(p.KnownDialogues) != 1 {
		t.Fatalf("phrase clear: %+v", p)
	}
	p.Clear("nope")
	if len(p.KnownKatakana) != 1 {
		t.Fatalf("unknown area cleared katakana: %+v", p)
	}
}

func TestMarkLevelCompletedIgnoresDuplicates(t *testing.T) {
	var p ProgressData
	p.MarkLevelCompleted("hiragana", 2)
	p.MarkLevelCompleted("hiragana", 2)
	if len(p.CompletedLevelsHiragana) != 1 || !p.LevelCompleted("hiragana", 2) {
		t.Fatalf("levels = %v", p.CompletedLevelsHiragana)
	}
}
