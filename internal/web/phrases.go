package web

import (
	"fmt"
	"log"
	"sort"

	"japan/internal/app"
	"japan/internal/data"
)

const phrasePromptPrefix = "phrase:"

// showPhraseSection is the hub opened from "Учим фразы": the lessons (the
// level course built by data.PhraseLevels, shared with the kana scripts),
// the trainer (the flow that used to start immediately), the full phrase
// list, dialogues composed from those phrases, and the dictionary of their
// words.
func (s *Session) showPhraseSection() bool {
	s.stopQuiz()
	return s.sendState(s.phraseSectionState())
}

// phraseSectionState builds the phrase hub view model without sending it, so a
// reloading tab can resume this screen (restoreView).
func (s *Session) phraseSectionState() *State {
	return &State{
		View:     ViewMenu,
		Title:    "Учим фразы",
		Subtitle: "Уроки по каталогу, тренажёр, список, диалоги или словарь слов из фраз",
		Back:     app.DestMainMenu,
		Menu: []MenuItem{
			{ID: levelsPrefix + "phrases", Label: "Уроки", Hint: "Уровни по 5 фраз с тестами", Icon: "pencil"},
			{ID: drillPrefix + "phrases", Label: "Тренажёр", Hint: "Отмечайте, можете ли перевести", Icon: "play"},
			{ID: listPrefix + "phrases", Label: "Список фраз", Hint: "Перевод и озвучка по нажатию", Icon: "book"},
			{ID: dialogPrefix + "phrases", Label: "Диалоги", Hint: dialogueCountLabel(len(data.Dialogues())), Icon: "chat"},
			{ID: dictPrefix + "phrases", Label: "Словарь", Hint: wordCountLabel(len(data.PhraseDictionary())), Icon: "dict"},
			{ID: grammarPrefix + "phrases", Label: "Грамматика", Hint: grammarCountLabel(len(data.GrammarTopics())), Icon: "grammar"},
		},
	}
}

// showPhraseList renders every phrase. Opening a row is handled in the
// browser: it reveals the translation and speaks the Japanese text.
func (s *Session) showPhraseList() bool {
	s.stopQuiz()
	return s.sendState(s.phraseListState())
}

// phraseListState builds the phrase catalog view model without sending it, so
// a reloading tab can resume this screen (restoreView).
func (s *Session) phraseListState() *State {
	return &State{
		View:       ViewPhraseList,
		Title:      "Список фраз",
		Subtitle:   "Нажмите на фразу, чтобы увидеть перевод и услышать её",
		Back:       phraseSection,
		PhraseList: phraseCatalog(),
	}
}

// phraseCatalog groups the phrase tables in a stable order for the list.
func phraseCatalog() *PhraseList {
	sources := []struct {
		label string
		table map[string]string
	}{
		{"Приветствия", data.CommonPhrases},
		{"Еда", data.FoodPhrases},
		{"Одежда", data.ClothesPhrases},
		{"Разное", data.EtcPhrases},
	}
	groups := make([]PhraseGroup, 0, len(sources))
	for _, src := range sources {
		keys := make([]string, 0, len(src.table))
		for k := range src.table {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		items := make([]PhraseItem, len(keys))
		for i, k := range keys {
			items[i] = PhraseItem{Text: k, Translation: src.table[k], Notes: data.PhraseNotes(k)}
		}
		groups = append(groups, PhraseGroup{Label: src.label, Items: items})
	}
	return &PhraseList{Groups: groups}
}

// showDialogues renders the scenes composed from the phrase catalog.
// Opening a line is handled in the browser: it reveals the translation and
// speaks the Japanese text.
func (s *Session) showDialogues() bool {
	s.stopQuiz()
	return s.sendState(s.dialoguesState())
}

// dialoguesState builds the dialogue screen view model without sending it, so
// a reloading tab can resume this screen (restoreView).
func (s *Session) dialoguesState() *State {
	catalog := data.AllPhrases()
	known := s.knownSet(dialogueTitleTable(), s.app.LoadProgress().KnownDialogues)
	src := data.Dialogues()
	cards := make([]DialogueCard, len(src))
	for i, d := range src {
		lines := make([]DialogueTurn, len(d.Lines))
		for j, ln := range d.Lines {
			lines[j] = DialogueTurn{Speaker: ln.Speaker, Text: ln.Text, Translation: catalog[ln.Text], Notes: data.PhraseNotes(ln.Text)}
		}
		cards[i] = DialogueCard{Title: d.Title, Lines: lines, Known: known[d.Title]}
	}
	return &State{
		View:      ViewDialogues,
		Title:     "Диалоги",
		Subtitle:  "Разверните диалог и отметьте, если он выучен",
		Back:      phraseSection,
		Dialogues: &DialogueList{Dialogues: cards},
	}
}

// toggleDialogueKnown flips the learned mark of one catalog dialogue and
// redraws the list. An unknown title is ignored.
func (s *Session) toggleDialogueKnown(title string) bool {
	titles := dialogueTitleTable()
	if _, ok := titles[title]; !ok {
		return s.showDialogues()
	}
	p := s.app.LoadProgress()
	known := s.knownSet(titles, p.KnownDialogues)
	if known[title] {
		delete(known, title)
	} else {
		known[title] = true
	}
	p.KnownDialogues = sortedKeyList(known)
	if err := s.app.SaveProgress(p); err != nil {
		log.Printf("web: save progress: %v", err)
	}
	return s.showDialogues()
}

// dialogueTitleTable is the set of dialogue titles, used both to count
// progress and to reject marks for titles that are not in the catalog.
func dialogueTitleTable() map[string]string {
	src := data.Dialogues()
	out := make(map[string]string, len(src))
	for _, d := range src {
		out[d.Title] = d.Title
	}
	return out
}

// showPhraseDict renders every unique word of the phrase tables. Speech is
// handled in the browser; opening the dictionary does not mark anything learned.
// A word counts as learned once every phrase it appears in is learned — marks
// are written to the progress when a phrase is learned (see learnPhrase), so
// those words are listed first (green cards), the rest follow.
func (s *Session) showPhraseDict() bool {
	s.stopQuiz()
	return s.sendState(s.dictState())
}

// dictState builds the dictionary view model without sending it, so a
// reloading tab can resume this screen (restoreView).
func (s *Session) dictState() *State {
	words := data.PhraseDictionary()
	p := s.app.LoadProgress()
	knownWord := s.knownWordSet(p)
	// Learned words first, unknown ones after; inside each group the original
	// (alphabetical) order of the dictionary is kept.
	order := make([]int, len(words))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return knownWord[words[order[a]].Text] && !knownWord[words[order[b]].Text]
	})
	items := make([]WordItem, len(words))
	knownCount := 0
	for i, idx := range order {
		w := words[idx]
		kn := knownWord[w.Text]
		if kn {
			knownCount++
		}
		items[i] = WordItem{Text: w.Text, Translation: w.Translation, Note: w.Note, Known: kn}
	}
	subtitle := "Нажмите на слово, чтобы услышать его"
	if knownCount > 0 {
		subtitle = fmt.Sprintf("Выученные (%d) — в начале списка. Нажмите на слово, чтобы услышать его", knownCount)
	}
	return &State{
		View:     ViewDict,
		Title:    "Словарь",
		Subtitle: subtitle,
		Back:     phraseSection,
		Dict:     &WordList{Words: items, Total: len(items)},
	}
}

// knownWordSet is the set of learned dictionary words of a progress snapshot.
// Words are marked when their phrases are learned (see learnPhrase), so the
// stored list is authoritative; it is unioned with a recomputation from the
// learned phrases so progress saved before words were persisted, or a word
// whose last phrase was marked elsewhere, still shows up as learned.
func (s *Session) knownWordSet(p app.ProgressData) map[string]bool {
	out := make(map[string]bool, len(p.KnownWords))
	for _, w := range p.KnownWords {
		out[w] = true
	}
	known := s.knownSet(s.phraseTable, p.KnownPhrases)
	for _, w := range data.PhraseDictionary() {
		if s.wordIsKnown(w.Text, known) {
			out[w.Text] = true
		}
	}
	return out
}

// wordIsKnown reports whether the dictionary word is mastered: it is known
// when every phrase of the catalog that contains it is marked as learned.
func (s *Session) wordIsKnown(word string, knownPhrases map[string]bool) bool {
	seen := false
	for phrase := range s.phraseTable {
		if !phraseHasWord(phrase, word) {
			continue
		}
		seen = true
		if !knownPhrases[phrase] {
			return false
		}
	}
	return seen
}

// recomputeKnownWords rebuilds the stored word list from the learned phrases:
// every dictionary word whose phrases are all learned becomes known.
func (s *Session) recomputeKnownWords(p *app.ProgressData) {
	known := s.knownSet(s.phraseTable, p.KnownPhrases)
	set := map[string]bool{}
	for _, w := range data.PhraseDictionary() {
		if s.wordIsKnown(w.Text, known) {
			set[w.Text] = true
		}
	}
	p.KnownWords = sortedKeyList(set)
}

// learnPhrase marks one phrase as learned and — the point of this flow — also
// marks the words of that phrase as learned. A content word (nouns, adjectives,
// verbs, ... everything except particles and set greetings) is marked right
// away: having translated a sentence that uses it means the user knows it, even
// if other sentences still contain it. Words shared with phrases that are not
// learned yet therefore do land in the dictionary instead of waiting for the
// whole catalog.
//
// Grammatical words (the topic particle は, です, greetings like こんにちは) are
// too frequent to mean anything on their own, so they keep the strict rule and
// only become known once every phrase containing them is learned.
//
// The updated progress is persisted once by the caller.
func (s *Session) learnPhrase(p *app.ProgressData, key string) {
	known := s.knownSet(s.phraseTable, p.KnownPhrases)
	known[key] = true
	p.KnownPhrases = sortedKeyList(known)

	stored := make(map[string]bool, len(p.KnownWords))
	for _, w := range p.KnownWords {
		stored[w] = true
	}

	set := map[string]bool{}
	for _, w := range p.KnownWords {
		set[w] = true
	}
	changed := false
	for _, w := range data.PhraseWords(key) {
		if stored[w] {
			continue
		}
		if !isGrammarWord(w) && !s.wordIsKnown(w, known) {
			// Content word: learning this very phrase is enough.
			set[w] = true
			changed = true
			continue
		}
		// Grammar word (or already mastered by the strict rule): mark it only
		// when no unlearned phrase keeps using it.
		if s.wordIsKnown(w, known) {
			set[w] = true
			changed = true
		}
	}
	if changed {
		p.KnownWords = sortedKeyList(set)
		return
	}
	// Nothing new was earned here; still reconcile the stored list with the
	// phrases (e.g. progress saved before words were persisted at all).
	recompute := false
	for _, w := range p.KnownWords {
		if phraseHasWord(key, w) {
			recompute = true
			break
		}
	}
	if recompute {
		s.recomputeKnownWords(p)
	}
}

// grammarWords are the function words of the phrase lexicon: particles, the
// copula and the fixed greetings. They appear in so many sentences that seeing
// them in one learned phrase proves nothing, so they are only marked known once
// every phrase containing them is learned. Every other lexicon entry is a
// content word and is marked as soon as one of its phrases is learned.
var grammarWords = map[string]bool{
	// Particles and conjunctions.
	"は": true, "か": true, "と": true,
	// Copula and its endings.
	"です": true,
	// Set phrases used as whole utterances.
	"はい":    true,
	"いいえ":   true,
	"こんにちは": true,
	"こんばんは": true,
	"さようなら": true,
}

// isGrammarWord reports whether the dictionary word is a function word that
// must wait for all of its phrases before being marked as known.
func isGrammarWord(word string) bool {
	return grammarWords[word]
}

// phrasesWithWords maps each of the given words to the catalog phrases whose
// tokenization produces it. It scans the phrase table once for all words.
func (s *Session) phrasesWithWords(words []string) map[string][]string {
	want := make(map[string]bool, len(words))
	for _, w := range words {
		want[w] = true
	}
	out := make(map[string][]string, len(words))
	for phrase := range s.phraseTable {
		seen := map[string]bool{}
		for _, w := range data.PhraseWords(phrase) {
			if want[w] && !seen[w] {
				seen[w] = true
				out[w] = append(out[w], phrase)
			}
		}
	}
	return out
}

// phraseHasWord reports whether the tokenizer of the phrase produces the word.
func phraseHasWord(phrase, word string) bool {
	for _, w := range data.PhraseWords(phrase) {
		if w == word {
			return true
		}
	}
	return false
}

// wordCountLabel is the dictionary counter, with the Russian plural of «слово».
func wordCountLabel(n int) string {
	return fmt.Sprintf("%d %s", n, ruPlural(n, "слово", "слова", "слов"))
}

func dialogueCountLabel(n int) string {
	return fmt.Sprintf("%d %s из фраз", n, ruPlural(n, "диалог", "диалога", "диалогов"))
}

func ruPlural(n int, one, few, many string) string {
	n %= 100
	if n >= 11 && n <= 14 {
		return many
	}
	switch n % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	default:
		return many
	}
}

func (s *Session) startPhrases() bool {
	// Fresh run: drop any leftover quiz and start with an empty rotation.
	s.stopQuiz()
	return s.askNextPhrase(nil, "")
}

// askNextPhrase picks the next phrase to show. exclude is the phrase the user
// just decided about ("unknown"); it must never come back immediately — the
// rotation has to move on to a different phrase (falling back to exclude only
// when it is the last unknown one left).
func (s *Session) askNextPhrase(retry map[string]bool, exclude string) bool {
	p := s.app.LoadProgress()
	known := s.knownSet(s.phraseTable, p.KnownPhrases)
	if len(known) >= len(s.phraseTable) {
		s.stopQuiz()
		return s.sendState(&State{
			View:  ViewDone,
			Title: "Все фразы выучены!",
			Back:  phraseSection,
			Done:  &DoneInfo{Message: fmt.Sprintf("Вы можете перевести все %d фраз. Отличная работа!", len(s.phraseTable))},
		})
	}
	queue := make([]string, 0, len(s.phraseTable))
	retryLeft := make([]string, 0)
	for k := range s.phraseTable {
		if known[k] {
			continue
		}
		queue = append(queue, k)
		if retry[k] && k != exclude {
			retryLeft = append(retryLeft, k)
		}
	}
	// Same rule as the kana quiz: never-shown phrases of this run come first
	// (a fresh start is always plain new material), only once everything has
	// been asked does the difficult-phrase pool take over.
	pool := queue
	if fresh := withoutTracked(queue, s.askedTrack); len(fresh) > 0 {
		pool = fresh
	} else if len(retryLeft) > 0 {
		pool = retryLeft
	}
	// Never re-show the phrase the user just marked as unknown: pick another
	// one from the pool so the rotation visibly moves forward. The exclusion
	// is unconditional — if the missed phrase is the last unknown one, the
	// flow ends with the "all done" screen instead of repeating it right
	// away; it comes back only after a fresh start or a reset.
	if exclude != "" {
		pool = withoutKeys(pool, exclude)
	}
	k, ok := s.pickQuizKey(pool, exclude)
	if !ok {
		s.stopQuiz()
		return s.sendState(&State{
			View:  ViewDone,
			Title: "Все фразы разобраны!",
			Back:  phraseSection,
			Done:  &DoneInfo{Message: "Оставшиеся сложные фразы вернутся при следующем заходе."},
		})
	}

	s.prompt = phrasePromptPrefix + k
	s.lastAsked = k
	s.trackKey(k)
	s.awaiting = awaitAnswer
	return s.sendState(&State{
		View:  ViewQuiz,
		Title: "Фразы",
		Back:  phraseSection,
		Quiz: &Quiz{
			Kind:    "phrase",
			Prompt:  k,
			Input:   true, // show the phrase action buttons (know / show / unknown / menu)
			Section: "phrases",
			Hint:    fmt.Sprintf("Уже выучено: %d из %d", knownIntersection(known, s.phraseTable), len(s.phraseTable)),
			Retry:   retry[k],
		},
	})
}

// handlePhraseChoice processes a button choice for the pending phrase:
// "know" marks it learned, "show" reveals the translation (staying on the
// same phrase), "unknown" puts it at the end of the rotation, "menu" leaves
// the flow.
func (s *Session) handlePhraseChoice(key, choice string) bool {
	value, ok := s.phraseTable[key]
	if !ok {
		return true
	}
	switch choice {
	case "show":
		// Reveal the translation but keep the phrase in front of the user:
		// the action buttons stay visible so they can still confirm ("know")
		// or skip ("unknown") this very phrase before moving on to the next
		// one. The session remains in awaitAnswer for this phrase.
		p := s.app.LoadProgress()
		known := s.knownSet(s.phraseTable, p.KnownPhrases)
		return s.sendState(&State{View: ViewQuiz, Title: "Фразы", Back: phraseSection, Quiz: &Quiz{
			Kind:        "phrase",
			Prompt:      key,
			Translation: value,
			Notes:       data.PhraseNotes(key),
			Section:     "phrases",
			Input:       true,
			Hint:        fmt.Sprintf("Уже выучено: %d из %d", knownIntersection(known, s.phraseTable), len(s.phraseTable)),
		}})
	case "menu":
		s.stopQuiz()
		return s.sendState(s.menuState())
	case "know", "unknown":
		p := s.app.LoadProgress()
		retry := map[string]bool{}
		if choice == "know" {
			// Marking a phrase learned also marks its words learned once the
			// last phrase using them is covered (see learnPhrase).
			s.learnPhrase(&p, key)
			if err := s.app.SaveProgress(p); err != nil {
				log.Printf("web: save progress: %v", err)
			}
		} else {
			retry[key] = true
		}
		s.stopQuiz()
		return s.askNextPhrase(retry, key)
	}
	return true
}
