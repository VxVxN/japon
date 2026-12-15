package data

import (
"sort"
"testing"
)

func TestDumpPhraseLevels(t *testing.T) {
table := AllPhrases()
all := make([]string, 0, len(table))
for k := range table {
all = append(all, k)
}
sort.Strings(all)
byCat := map[string][]string{}
for _, k := range all {
c := phraseCategory(k)
byCat[c] = append(byCat[c], k)
}
var cats []string
for _, c := range phraseCategoryOrder {
if len(byCat[c]) > 0 {
cats = append(cats, c)
delete(byCat, c)
}
}
t.Logf("len(byCat) after deletes=%d", len(byCat))
extra := make([]string, 0, len(byCat))
for c := range byCat {
extra = append(extra, c)
}
sort.Strings(extra)
t.Logf("extra=%v", extra)
}
