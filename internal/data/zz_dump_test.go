package data

import (
"fmt"
"sort"
"testing"
)

func TestZZDumpLevels(t *testing.T) {
all := AllPhrases()
out := fmt.Sprintf("ALL=%d\n", len(all))
cats := map[string]int{}
for k := range all {
cats[phraseCategory(k)]++
}
for c, n := range cats {
out += fmt.Sprintf("cat %s = %d\n", c, n)
}
out += fmt.Sprintf("Common=%d Food=%d Clothes=%d Etc=%d\n", len(CommonPhrases), len(FoodPhrases), len(ClothesPhrases), len(EtcPhrases))
levels := PhraseLevels()
out += fmt.Sprintf("levels=%d\n", len(levels))
for _, l := range levels {
keys := []string{}
for k := range l.NewPhrases {
keys = append(keys, k)
}
sort.Strings(keys)
out += fmt.Sprintf("%s | review=%v | total=%d", l.Label, l.Review, len(l.Phrases))
if !l.Review {
out += fmt.Sprintf(" | new: %v", keys)
}
out += "\n"
}
t.Fatal(out)
}
