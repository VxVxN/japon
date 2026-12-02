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

	// Ask only about phrases that are still unknown. The queue is rebuilt
	// after every decision (see the loop below), so a phrase just marked as
	// "I can't translate" cannot be re-asked as the very next card: it stays
	// in the rotation but returns only after at least one other pending
	// phrase was shown.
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
			_ = a.listenOnce(func(key keys.Key) bool {
				switch key.String() {
				case "0":
					a.Exit(0)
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
						a.Exit(0)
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
			if done {
				break
			}
			if sourceSpent(a.Listener) {
				// The key source ran dry without an explicit choice on this
				// phrase: end the flow instead of spinning forever on
				// unanswered menus.
				stillListening = false
				break
			}
		}
		if !stillListening {
			return true
		}
		if skipPhrase {
			return false
		}
		if a.exitRequested {
			// The Exit hook (a test fake) returned instead of terminating the
			// process: stop consuming keys right away so nothing after the
			// exit request is ever read.
			return true
		}
		fmt.Fprintln(a.Out)
		// The key source ran dry without an explicit choice on this phrase:
		// end the flow instead of spinning forever on unanswered menus.
		return sourceSpent(a.Listener)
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
