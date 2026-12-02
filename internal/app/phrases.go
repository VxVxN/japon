package app

import (
	"fmt"
	"math/rand"
	"sort"

	"atomicgo.dev/keyboard/keys"
)

// printLearningPhrasesMenu prints the per-phrase menu.
func (a *App) printLearningPhrasesMenu() {
	fmt.Fprint(a.Out, "1: I can translate\n2: Show translation\n3: I can't translate\n4: Go back to the main menu\n0: Exit\n")
}

// RunLearningPhrases walks through the given phrase set. Phrases are shown in
// random order and progress is persisted: phrases the user already confirmed
// they can translate ("I can translate") are skipped in later sessions, while
// phrases marked as not translatable stay in the rotation. When every phrase
// is known, a completion message is printed instead of asking anything.
//
// For each phrase the user either confirms they can translate it ("1"), asks
// to see the translation ("2" — the translation is shown and the menu stays
// in place), marks the phrase as not translatable ("3"), returns to the main
// menu ("4") or exits ("0"/Esc).
func (a *App) RunLearningPhrases(phrases map[string]string) {
	// Restore previously learned phrases so they are not shown again. Only
	// keys that exist in the current data set are trusted.
	known := map[string]bool{}
	for _, k := range a.LoadProgress().KnownPhrases {
		if _, ok := phrases[k]; ok {
			known[k] = true
		}
	}

	markKnown := func(k string) {
		if known[k] {
			return
		}
		known[k] = true
		list := make([]string, 0, len(known))
		for kk := range known {
			list = append(list, kk)
		}
		sort.Strings(list)
		p := a.LoadProgress()
		p.KnownPhrases = list
		_ = a.SaveProgress(p)
	}

	// Ask only about phrases that are still unknown, in random order.
	remaining := func() []string {
		out := make([]string, 0, len(phrases))
		for k := range phrases {
			if !known[k] {
				out = append(out, k)
			}
		}
		rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		return out
	}

	showPhrase := func(k string) bool { // returns true if the flow should stop
		value := phrases[k]
		printedTranslation := false
		fmt.Fprintln(a.Out, k)
		fmt.Fprintln(a.Out)
		a.printLearningPhrasesMenu()

		stillListening := true
		skipPhrase := false
		for stillListening {
			// Read one key per step: events queued for later phrases stay in
			// the source until their own card is shown (matching the real
			// terminal, where every menu listens live for the next keypress).
			done := false
			delivered := false
			_ = a.listenOnce(func(key keys.Key) bool {
				delivered = true
				switch key.String() {
				case "0":
					// requestExit sets exitRequested before invoking the Exit
					// hook; test fakes return from it, so the flow must stop
					// consuming keys right away.
					a.requestExit(0)
					stillListening = false
					done = true
				case "1":
					markKnown(k)
					a.Clean()
					skipPhrase = true
					done = true
				case "2":
					// Show the translation but keep the menu in place.
					if !printedTranslation {
						fmt.Fprintf(a.Out, "%s - %s\n", k, value)
						printedTranslation = true
					}
				case "3":
					a.Clean()
					skipPhrase = true
					done = true
				case "4":
					a.NavigateTo(DestMainMenu)
					stillListening = false
					done = true
				default:
					if key.Code == keys.Escape {
						a.requestExit(0)
						stillListening = false
						done = true
					} else {
						a.Clean()
						printedTranslation = false
						a.printLearningPhrasesMenu()
					}
				}
				return done
			})
			if !delivered {
				// The key source ran dry without an explicit choice on this
				// phrase. On a real terminal the menu would simply keep
				// waiting for the next keypress, so the flow does not treat
				// this as a user decision: the caller rebuilds the queue and
				// the remaining phrases are re-asked (which is also what the
				// "I can't translate" rotation expects). Only an actual exit
				// request stops everything.
				return a.exitRequested
			}
			if done {
				break
			}
		}
		if !stillListening {
			return true
		}
		if skipPhrase {
			return false
		}
		// The loop can only end here when the source ran dry mid-phrase.
		return true
	}

	rounds := 0
	queue := remaining()
	for {
		if a.exitRequested {
			// An exit was requested inside showPhrase; with the real os.Exit
			// this line is unreachable, but test fakes return from the hook,
			// so the flow must stop here without touching the key queue.
			return
		}
		if len(queue) == 0 {
			if rounds == 0 {
				a.Clean()
				fmt.Fprintln(a.Out, "You already know all the phrases!")
				fmt.Fprintln(a.Out, "\nPress Enter to return to the menu...")
				a.waitForEnter()
				a.NavigateTo(DestMainMenu)
			} else {
				// Everything was learned during this session: celebrate and
				// finish without an extra navigation - the caller (menu
				// dispatcher) returns to the main menu on its own.
				fmt.Fprintln(a.Out, "\nAll phrases learned! Well done!")
			}
			return
		}

		for idx, k := range queue {
			if known[k] {
				// Learned meanwhile (e.g. confirmed on an earlier screen of
				// this pass): skip it silently.
				continue
			}
			if showPhrase(k) {
				return
			}
			// Rebuild the queue from the phrases that are still unknown,
			// keeping the not-yet-shown tail of the current pass in front so
			// fresh material always precedes the missed phrases, and never
			// putting the just-skipped phrase back as the next card.
			if len(known) < len(phrases) {
				tail := make([]string, 0, len(queue))
				for _, kk := range queue[idx+1:] {
					if !known[kk] {
						tail = append(tail, kk)
					}
				}
				fresh := make([]string, 0, len(phrases))
				for _, kk := range remaining() {
					if kk != k {
						fresh = append(fresh, kk)
					}
				}
				queue = append(tail, fresh...)
			} else {
				queue = nil
			}
			break
		}
		if sourceSpent(a.Listener) && !a.exitRequested {
			// The key source ran dry (exhausted fake sequence in tests, closed
			// web session): every unanswered menu would spin forever waiting
			// for a keypress that can never arrive, so the flow ends here. On
			// a real terminal with live input this never triggers: pressing
			// "3" ("I can't translate") simply moves on to the next phrase and
			// the rotation keeps going until everything is learned or the
			// user leaves via "4"/"0"/Esc.
			return
		}
		rounds++
		// Unknown phrases are re-asked (reshuffled) until everything is known.
	}
}

// SortedPhraseKeys returns phrase keys in deterministic (sorted) order.
func SortedPhraseKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
