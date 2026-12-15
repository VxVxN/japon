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

// PhraseLevels builds the ordered level schedule of the phrase catalog. Study
// lessons alternate between the topics instead of finishing one topic before
// starting the next: the course opens with greetings, continues with food,
// then clothing, then the rest, and comes back to greetings for the next
// lesson — so consecutive lessons never repeat a topic while one still has
// fresh phrases:
//
//	1 = Приветствия 1..5, 2 = Еда 1..5, 3 = Одежда 1..5, 4 = Разное 1..5,
//	тест(1+2), 5 = Приветствия 6..10, 6 = Еда 6..10, ...
//
// Inside each topic the phrases come in sorted order, so every lesson stays
// inside a single category — a mixed lesson like «bread + good evening» never
// appears. Tests follow the same rhythm as the lessons: after every pair of
// study lessons there is a test over exactly those two (the pair may span two
// topics, since that is what the learner has just seen); once a topic has more
// than one pair, its last lesson is additionally followed by a consolidation
// test over the whole topic. A leftover single lesson at the end of a topic
// gets its own test, and the schedule always ends with one closing test over
// the entire catalog. Topics are taken in display order (see
// phraseCategoryOrder), which keeps the schedule stable across runs.
func PhraseLevels() []*PhraseLevel {
	return phraseLevelsFor(AllPhrases())
}

// phraseLevelsFor builds the schedule over an arbitrary phrase table; the web
// layer uses the merged catalog, tests can feed smaller tables. Keys are
// bucketed by their topic; the buckets are then dealt out in turn so the
// topics alternate from lesson to lesson.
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
	known := make(map[string]bool, len(phraseCategoryOrder))
	var cats []string
	for _, c := range phraseCategoryOrder {
		known[c] = true
		if len(byCat[c]) > 0 {
			cats = append(cats, c)
		}
	}
	// Topics unknown to the catalog (possible for tables fed by tests) keep
	// their place at the end, alphabetically.
	var extra []string
	for c := range byCat {
		if !known[c] {
			extra = append(extra, c)
		}
	}
	sort.Strings(extra)
	cats = append(cats, extra...)
	keys := make([]string, 0, len(all))
	for _, c := range cats {
		keys = append(keys, byCat[c]...)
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

	// Lessons are dealt out topic by topic in turn: the first lesson takes the
	// head of the greeting queue, the next one the head of the food queue, and
	// so on, cycling back to greetings afterwards. So the topics alternate from
	// one lesson to the next instead of being studied one after another, while
	// every individual lesson still stays inside a single topic. Crucially, a
	// short topic (a handful of phrases, or even a single leftover one) still
	// becomes a lesson of its own instead of being merged into the neighbouring
	// topic's slice: each queue is sliced on its own, only their heads are
	// interleaved.
	pos := make(map[string]int, len(cats)) // how much of a topic's queue is dealt
	pending := func() bool {
		for _, c := range cats {
			if pos[c] < len(byCat[c]) {
				return true
			}
		}
		return false
	}
	// take hands out the next phraseLevelSize phrases of the topic ci (or the
	// remainder of its queue), advancing that topic's cursor.
	take := func(ci int) []string {
		group := byCat[cats[ci]]
		i := pos[cats[ci]]
		end := i + phraseLevelSize
		if end > len(group) {
			end = len(group)
		}
		pos[cats[ci]] = end
		return group[i:end]
	}
	// finished reports whether a topic has no phrases left to introduce; the
	// consolidation test of a topic waits until its very last lesson ran.
	finished := func(c string) bool { return pos[c] >= len(byCat[c]) }

	var pair []string  // the study lessons waiting for their shared test
	var pairCats []int // the topics those lessons came from
	// closePair writes the test over the lessons collected so far and, once a
	// topic that spans more than one pair of lessons is fully dealt, adds the
	// consolidation test over all of its phrases (the pair-test already covers
	// a two-lesson topic). Only the topic of the most recent lesson can have
	// just run out.
	closePair := func() {
		add(pair, nil, true)
		last := cats[pairCats[len(pairCats)-1]]
		if finished(last) && len(byCat[last]) > 2*phraseLevelSize {
			add(byCat[last], nil, true)
		}
		pair, pairCats = nil, nil
	}
	for pending() {
		for ci, c := range cats {
			if finished(c) {
				continue
			}
			lesson := take(ci)
			add(lesson, categoriesOf(lesson), false)
			pair = append(pair, lesson...)
			pairCats = append(pairCats, ci)
			if len(pairCats) == 2 {
				closePair()
			}
		}
		// A lesson left without a partner — either because the course ends on
		// an odd count, or because it is the only topic with fresh phrases
		// while the others are learned already — still deserves its test. It
		// is deliberately not merged into a neighbouring topic's slice: every
		// lesson stays inside one category.
		if len(pairCats) == 1 && (finished(cats[pairCats[0]]) || !pending()) {
			closePair()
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
