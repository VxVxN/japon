package web

import (
	"fmt"
	"log"

	"japan/internal/data"
)

// The grammar screen is the theory part of the phrase hub: expandable lesson
// cards built from data.GrammarTopics. Unlike the catalog screens it mutates
// progress: opening a topic marks it read (persisted once, on first open), so
// the list can show which lessons were already looked at.

// showGrammar renders the grammar topic list with every card folded; opening
// one goes through markGrammarRead.
func (s *Session) showGrammar() bool {
	s.stopQuiz()
	return s.sendState(s.grammarState(""))
}

// grammarState builds the grammar view model without sending it, so a
// reloading tab can resume this screen (restoreView). openID is the topic to
// render unfolded ("" for none).
func (s *Session) grammarState(openID string) *State {
	src := data.GrammarTopics()
	p := s.app.LoadProgress()
	read := make(map[string]bool, len(p.ReadTopics))
	for _, id := range p.ReadTopics {
		read[id] = true
	}
	cards := make([]GrammarCard, len(src))
	readCount := 0
	for i, t := range src {
		wasRead := read[t.ID]
		if wasRead {
			readCount++
		}
		open := t.ID == openID
		cards[i] = GrammarCard{
			ID:       t.ID,
			Title:    t.Title,
			Subtitle: t.Subtitle,
			Summary:  t.Summary,
			Points:   grammarSections(t.Points),
			Examples: grammarExamples(t.Examples),
			Tip:      t.Tip,
			Read:     wasRead,
			Open:     open,
		}
		if open && !wasRead {
			readCount++
		}
	}
	return &State{
		View:     ViewGrammar,
		Title:    "Грамматика",
		Subtitle: "Как устроены фразы: частицы и связки. Разверните тему, чтобы прочитать",
		Back:     phraseSection,
		Grammar:  &GrammarList{Topics: cards, Total: len(cards), Read: readCount},
	}
}

// grammarSections converts one topic's explanation blocks to the view model.
func grammarSections(points []data.GrammarPoint) []GrammarSection {
	out := make([]GrammarSection, len(points))
	for i, p := range points {
		out[i] = GrammarSection{Heading: p.Heading, Lines: p.Lines}
	}
	return out
}

// grammarExamples converts one topic's demonstration sentences to the view
// model. When an example is itself a phrase of the catalog, its translation is
// taken from there so the gloss always matches the trainer; the hand-written
// gloss in the topic data is the fallback.
func grammarExamples(src []data.GrammarExample) []GrammarExampleVM {
	catalog := data.AllPhrases()
	out := make([]GrammarExampleVM, len(src))
	for i, ex := range src {
		tr := ex.Translation
		if v, ok := catalog[ex.Ja]; ok {
			tr = v
		}
		out[i] = GrammarExampleVM{Text: ex.Ja, Translation: tr, Note: ex.Note}
	}
	return out
}

// markGrammarRead opens one topic: it redraws the list with the card unfolded
// and, on the first open, persists the topic as read. An unknown id just
// redraws the plain list.
func (s *Session) markGrammarRead(id string) bool {
	if _, ok := data.GrammarTopicByID(id); !ok {
		return s.showGrammar()
	}
	p := s.app.LoadProgress()
	found := false
	for _, t := range p.ReadTopics {
		if t == id {
			found = true
			break
		}
	}
	if !found {
		p.ReadTopics = append(p.ReadTopics, id)
		if err := s.app.SaveProgress(p); err != nil {
			log.Printf("web: save progress: %v", err)
		}
	}
	return s.sendState(s.grammarState(id))
}

// grammarCountLabel is the menu hint of the grammar card: how many topics the
// section has, with the Russian plural of «тема».
func grammarCountLabel(n int) string {
	return fmt.Sprintf("%d %s о частицах и связках", n, ruPlural(n, "тема", "темы", "тем"))
}
