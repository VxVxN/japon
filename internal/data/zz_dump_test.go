package data

import (
"fmt"
"sort"
"testing"
)

func TestDumpSchedule(t *testing.T) {
for _, tc := range []struct {
name string
tbl  map[string]string
kata bool
}{
{"hira", Hiragana, false},
{"kata", Katakana, true},
} {
ls := ScriptLevels(tc.tbl, tc.kata)
fmt.Printf("--- %s: %d levels ---\n", tc.name, len(ls))
covered := map[string]bool{}
for _, l := range ls {
ks := make([]string, 0, len(l.Kana))
for k := range l.Kana {
ks = append(ks, k)
covered[k] = true
}
sort.Slice(ks, func(i, j int) bool { return ks[i] < ks[j] })
nk := 0
if l.NewKana != nil {
nk = len(l.NewKana)
}
fmt.Printf("%2d rows=%v review=%-5v new=%-2d total=%-2d %s\n", l.Number, l.Rows, l.Review, nk, len(l.Kana), l.Label)
}
missing := []string{}
for k := range tc.tbl {
if !covered[k] {
missing = append(missing, k)
}
}
fmt.Printf("MISSING(%d): %v\n", len(missing), missing)
}
}
