package data

import (
	"sort"
	"strconv"
	"strings"
)

// PhraseLevel describes one study level of the phrase course. It mirrors
// Level for kana: a numbered step with a short label, the items it covers,
// whether it is a test over earlier levels, and which phrases are new here.
type PhraseLevel struct {
	Number    int               // 1-based level number
	Label     string            // short label, e.g. "1 · Приветствия" or "7 · тест"
	Review    bool              // true when the level is a test over earlier ones
	Phrases   map[string]string // every phrase of the level (incl. previously learned)
	NewPhrases map[string]string // phrases introduced by this level (nil on reviews)
}

// phraseLevelSize is how many phrases a single study level introduces. The
// catalog is walked in sorted order, so every lesson stays small enough to
// read through card by card before its quiz — the same idea as a gojuon row
// being one kana lesson.
const phraseLevelSize = 5

// PhraseLevels builds the ordered level schedule of the phrase catalog:
//
//	1 = phrases 1..5, 2 = phrases 6..10, 3 = test(1+2),
//	4 = phrases 11..15, 5 = phrases 16..20, 6 = test(4+5), 7 = test(all so far), ...
//
// Every pair of study lessons is closed by a test over just those two, and
// from the second pair on a consolidation test repeats everything learned so
// far. A leftover single lesson at the end gets its own test, and the
// schedule always ends with one closing test over the whole catalog. Phrases
// come in sorted order, which keeps the schedule stable across runs.
func PhraseLevels() []*PhraseLevel {
	return phraseLevelsFor(AllPhrases())
}

// phraseLevelsFor builds the schedule over an arbitrary phrase table; the web
// layer uses the merged catalog, tests can feed smaller tables.
func phraseLevelsFor(table map[string]string) []*PhraseLevel {
	keys := make([]string, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var levels []*PhraseLevel

	// add appends one level over the given phrase keys. names lists the
	// category labels shown in the label of a study lesson; review marks a
	// test, which introduces nothing new.
	add := func(group []string, names []string, review bool) {
		phrases := make(map[string]string, len(group))
		newPhrases := map[string]string{}
		for _, k := range group {
			phrases[k] = table[k]
			if !review {
				newPhrases[k] = table[k]
			}
		}
		n := len(levels) + 1
		label := strconv.Itoa(n) + " \u00b7 "
		switch {
		case review:
			label += "тест"
			newPhrases = nil
		default:
			label += strings.Join(names, " + ")
		}
		if len(newPhrases) == 0 {
			newPhrases = nil
		}
		levels = append(levels, &PhraseLevel{Number: n, Label: label, Review: review, Phrases: phrases, NewPhrases: newPhrases})
	}

	// categoriesOf names the phrase groups one lesson spans, in reading order.
	categoriesOf := func(group []string) []string {
		seen := map[string]bool{}
		var out []string
		for _, k := range group {
			c := phraseCategory(k)
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
		if len(out) == 0 {
			out = []string{"фразы"}
		}
		return out
	}

	// Lessons consume the sorted catalog slice by slice; a shorter tail is
	// still one lesson. Tests are added after each pair of lessons exactly as
	// the kana schedule does it for gojuon rows.
	for i := 0; i < len(keys); {
		end := i + phraseLevelSize
		if end > len(keys) {
			end = len(keys)
		}
		first := keys[i:end]
		add(first, categoriesOf(first), false)
		i = end
		if i >= len(keys) {
			// A leftover single lesson still deserves its test.
			add(first, nil, true)
			break
		}
		end = i + phraseLevelSize
		if end > len(keys) {
			end = len(keys)
		}
		second := keys[i:end]
		add(second, categoriesOf(second), false)
		i = end
		add(append(append([]string{}, first...), second...), nil, true)
		if len(levels) > 2 {
			add(keys[:i], nil, true)
		}
	}
	// Closing test over every phrase of the catalog.
	add(keys, nil, true)
	return levels
}

// phraseCategory returns the display name of the topic group a catalog
// phrase belongs to ("Приветствия", "Еда", ...). Unknown phrases fall back
// to "Разное".
func phraseCategory(phrase string) string {
	for _, g := range []struct {
		label string
		table map[string]string
	}{
		{"Приветствия", CommonPhrases},
		{"Еда", FoodPhrases},
		{"Одежда", ClothesPhrases},
		{"Разное", EtcPhrases},
	} {
		if _, ok := g.table[phrase]; ok {
			return g.label
		}
	}
	return "Разное"
}

// PhraseOrder lists the catalog phrases in the course order (sorted), used to
// keep study decks and quiz pools deterministic instead of map-random.
func PhraseOrder(table map[string]string) []string {
	out := make([]string, 0, len(table))
	for k := range table {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
