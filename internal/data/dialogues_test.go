package data

import "testing"

func TestDialoguesUseCatalogPhrases(t *testing.T) {
	all := AllPhrases()
	dialogues := Dialogues()
	if len(dialogues) == 0 {
		t.Fatal("no dialogues")
	}
	seenTitle := map[string]bool{}
	for _, d := range dialogues {
		if seenTitle[d.Title] {
			t.Errorf("dialogue title %q is used twice", d.Title)
		}
		seenTitle[d.Title] = true
		if d.Title == "" {
			t.Fatal("dialogue without a title")
		}
		if len(d.Lines) < 2 {
			t.Fatalf("dialogue %q has %d lines", d.Title, len(d.Lines))
		}
		var prev string
		for i, ln := range d.Lines {
			if ln.Speaker != SpeakerA && ln.Speaker != SpeakerB {
				t.Errorf("%s line %d: speaker %q", d.Title, i, ln.Speaker)
			}
			if i > 0 && ln.Speaker == prev {
				t.Errorf("%s line %d: speaker %s speaks twice in a row", d.Title, i, ln.Speaker)
			}
			prev = ln.Speaker
			if all[ln.Text] == "" {
				t.Errorf("%s line %d: %q is not in the phrase catalog", d.Title, i, ln.Text)
			}
		}
	}
}
