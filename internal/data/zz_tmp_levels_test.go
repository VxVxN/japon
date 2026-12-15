package data

import (
"fmt"
"testing"
)

func TestZZPrintLevels(t *testing.T) {
ls := PhraseLevels()
fmt.Println("total levels:", len(ls))
n := len(ls)
if n > 25 {
n = 25
}
for _, l := range ls[:n] {
fmt.Printf("%d review=%v phrases=%d new=%d label=%s\n", l.Number, l.Review, len(l.Phrases), len(l.NewPhrases), l.Label)
}
}
