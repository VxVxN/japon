package web

import (
	"math/rand"
	"sort"
	"strings"
)

// trackKey marks a kana/phrase key as already shown in the current run.
func (s *Session) trackKey(k string) {
	if s.askedTrack == nil {
		s.askedTrack = map[string]bool{}
	}
	s.askedTrack[k] = true
}

// pickQuizKey chooses the next quiz prompt out of a candidate pool:
//   - exclude (the just-answered key) is always dropped first;
//   - candidates never shown in this run are preferred over ones already
//     asked, so the deck visibly rotates through fresh material;
//   - within the preferred group the order is shuffled;
//   - when only the excluded key remains, ok is false and the caller ends
//     the rotation instead of repeating the card immediately.
func (s *Session) pickQuizKey(pool []string, exclude string) (k string, ok bool) {
	cand := make([]string, 0, len(pool))
	fresh := make([]string, 0, len(pool))
	for _, key := range pool {
		if key == exclude {
			continue
		}
		cand = append(cand, key)
		if !s.askedTrack[key] {
			fresh = append(fresh, key)
		}
	}
	if len(fresh) > 0 {
		cand = fresh
	}
	if len(cand) == 1 && cand[0] == s.lastAsked && exclude != "" {
		// Only the previous card is left besides the excluded one: end the
		// rotation rather than showing the same prompt twice in a row.
		return "", false
	}
	if len(cand) == 0 {
		return "", false
	}
	rand.Shuffle(len(cand), func(i, j int) { cand[i], cand[j] = cand[j], cand[i] })
	return cand[0], true
}

// mapFromSet converts a kana set to a reading-less map usable with
// data.OrderKana (the values are ignored by the ordering).
func mapFromSet(set map[string]bool) map[string]string {
	out := make(map[string]string, len(set))
	for k := range set {
		out[k] = ""
	}
	return out
}

func poolOfUnknown(pool []string, known map[string]bool) int {
	n := 0
	for _, k := range pool {
		if !known[k] {
			n++
		}
	}
	return n
}

func (s *Session) knownSet(table map[string]string, list []string) map[string]bool {
	known := map[string]bool{}
	for _, k := range list {
		if _, ok := table[k]; ok {
			known[k] = true
		}
	}
	return known
}

func sortedKeyList(known map[string]bool) []string {
	out := make([]string, 0, len(known))
	for k := range known {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func knownIntersection(known map[string]bool, table map[string]string) int {
	n := 0
	for k := range known {
		if _, ok := table[k]; ok {
			n++
		}
	}
	return n
}

// ptr returns a pointer to b, used for the optional *bool field of Quiz.
func ptr(b bool) *bool { return &b }

func wrongAnswerHint(answer string) string {
	if strings.TrimSpace(answer) == "" {
		return "Пустой ответ — попробуйте ещё раз."
	}
	return "Неверно. Этот знак вернётся в очереди позже, но не сразу."
}

// withoutKeys returns a copy of pool with every occurrence of key removed.
func withoutKeys(pool []string, key string) []string {
	out := make([]string, 0, len(pool))
	for _, k := range pool {
		if k != key {
			out = append(out, k)
		}
	}
	return out
}

// withoutTracked returns the candidates that have not been shown during the
// current quiz run yet (the complement of askedTrack), preserving order.
func withoutTracked(candidates []string, asked map[string]bool) []string {
	out := make([]string, 0, len(candidates))
	for _, k := range candidates {
		if !asked[k] {
			out = append(out, k)
		}
	}
	return out
}

// retryKeys returns the keys that were missed earlier in this rotation and
// are still pending, preserving the order of candidates. The just-answered
// key (exclude) is never included: after an error the user must see a
// different element first, so the "was difficult — try again" card can only
// appear later in the queue, never as the immediate next question.
func retryKeys(candidates []string, retried map[string]bool, exclude string) []string {
	out := make([]string, 0, len(retried))
	for _, k := range candidates {
		if retried[k] && k != exclude {
			out = append(out, k)
		}
	}
	return out
}
