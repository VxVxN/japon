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
	Number     int               // 1-based level number
	Label      string            // short label, e.g. "1 · Приветствия" or "7 · тест"
	Review     bool              // true when the level is a test over earlier ones
	Phrases    map[string]string // every phrase of the level (incl. previously learned)
	NewPhrases map[string]string // phrases introduced by this level (nil on reviews)
}

// phraseLevelSize is how many phrases a single study level introduces. The
// catalog is walked in sorted order, so every lesson stays small enough to
// read through card by card before its quiz — the same idea as a gojuon row
// being one kana lesson.
const phraseLevelSize = 5

// PhraseLevels builds the ordered level schedule of the phrase catalog. The
// phrases are grouped by their topic first — every lesson stays inside one
// category, so a mixed lesson like «bread + good evening» never appears:
//
//	Приветствия: 1 = phrases 1..5, 2 = phrases 6..10, 3 = test(1+2), ...
//	Еда:         next lessons, ...
//	...
//
// Inside each topic the phrases come in sorted order. Every pair of study
// lessons is closed by a test over just those two, and once a topic has more
// than one pair its last lesson is additionally followed by a consolidation
// test over the whole topic. A leftover single lesson at the end of a topic
// gets its own test, and the schedule always ends with one closing test over
// the entire catalog. Topics are walked in display order (see
// phraseCategoryOrder), which keeps the schedule stable across runs.
func PhraseLevels() []*PhraseLevel {
	return phraseLevelsFor(AllPhrases())
}

// phraseLevelsFor builds the schedule over an arbitrary phrase table; the web
// layer uses the merged catalog, tests can feed smaller tables. Keys are
// bucketed by their topic and consumed slice by slice within every bucket.
func phraseLevelsFor(table map[string]string) []*PhraseLevel {
	// Bucket the keys by topic, walking the sorted key list so both the
	// phrases inside a topic and the topic sequence stay deterministic.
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
	// Topics unknown to the catalog (possible for tables fed by tests) keep
	// their place at the end, alphabetically.
	extra := make([]string, 0, len(byCat))
	for c := range byCat {
		extra = append(extra, c)
	}
	sort.Strings(extra)
	cats = append(cats, extra...)
	keys := make([]string, 0, len(all))
	for _, c := range cats {
		keys = append(keys, byCat[c]...)
	}
	// catEnd[i] is the index one past the last key of topic i, keysStart[i]
	// the index of its first key.
	catEnd := make([]int, 0, len(cats))
	keysStart := make([]int, 0, len(cats))
	pos := 0
	for _, c := range cats {
		keysStart = append(keysStart, pos)
		pos += len(byCat[c])
		catEnd = append(catEnd, pos)
	}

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

	// Lessons consume every topic slice by slice; a shorter tail is still one
	// lesson. Tests are added after each pair of lessons exactly as the kana
	// schedule does it for gojuon rows, and the last pair of a multi-pair
	// topic is additionally closed by a consolidation over that topic. The
	// pair boundaries never cross a topic border: when a topic ends in the
	// middle of a pair, its leftover single lesson gets its own test right
	// away and the next topic starts a fresh pair.
	ci := 0 // index of the topic the current position belongs to
	endOfCat := func(i int) bool { return ci+1 < len(catEnd) && i == catEnd[ci] }
	for i := 0; i < len(keys); {
		end := i + phraseLevelSize
		if e := catEnd[ci]; end > e {
			end = e
		}
		first := keys[i:end]
		add(first, categoriesOf(first), false)
		pairStart := i // first lesson of the pair currently being built
		i = end
		if i >= len(keys) {
			// A leftover single lesson at the end of the catalog still
			// deserves its test.
			add(first, nil, true)
			break
		}
		if endOfCat(i) {
			// The topic ended on an odd lesson: test it alone before the
			// next topic opens its own pair.
			add(first, nil, true)
			ci++
			continue
		}
		end = i + phraseLevelSize
		if e := catEnd[ci]; end > e {
			end = e
		}
		second := keys[i:end]
		add(second, categoriesOf(second), false)
		lastOfCat := endOfCat(end)
		i = end
		add(append(append([]string{}, first...), second...), nil, true)
		if lastOfCat {
			// Consolidation over the whole topic once it spans more than
			// one pair of lessons (the pair-test above already covers a
			// two-lesson topic).
			if pairStart != keysStart[ci] {
				add(keys[keysStart[ci]:i], nil, true)
			}
			ci++
		}
	}
	// Closing test over every phrase of the catalog.
	add(keys, nil, true)
	return levels
}

// phraseCategoryOrder lists the catalog topics in display order; the level
// schedule walks them (and every lesson inside one topic) in this sequence.
var phraseCategoryOrder = []string{"Приветствия", "Еда", "Одежда", "Разное"}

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

// PhraseOrder lists the catalog phrases in the course order — grouped by
// topic and sorted inside every topic, matching the level schedule (see
// PhraseLevels) so study decks and quiz pools follow the lesson sequence.
func PhraseOrder(table map[string]string) []string {
	out := make([]string, 0, len(table))
	for _, c := range phraseCategoryOrder {
		for _, k := range tableKeys(table) {
			if phraseCategory(k) == c {
				out = append(out, k)
			}
		}
	}
	// Phrases unknown to the catalog follow at the end, alphabetically.
	placed := make(map[string]bool, len(out))
	for _, k := range out {
		placed[k] = true
	}
	for _, k := range tableKeys(table) {
		if !placed[k] {
			out = append(out, k)
		}
	}
	return out
}

// tableKeys lists the keys of a phrase table in sorted order.
func tableKeys(table map[string]string) []string {
	out := make([]string, 0, len(table))
	for k := range table {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
