package recordingjobs

import (
	"strings"
	"testing"
)

func TestRecordingVocabularyPromptIsShort(test *testing.T) {
	test.Parallel()
	terms := make([]string, 0, 400)
	for index := 0; index < 400; index++ {
		terms = append(terms, "Termname"+strings.Repeat("x", index%20))
	}
	prompt := recordingVocabularyPrompt(terms)
	if !strings.HasPrefix(prompt, recordingVocabularyPromptIntroduction+"Termname") || len(prompt) > recordingVocabularyPromptCharacters || strings.Count(prompt, ",") >= recordingVocabularyPromptTermCount {
		test.Fatalf("the hint is bounded: %d characters %q", len(prompt), prompt)
	}
	if recordingVocabularyPrompt(nil) != "" {
		test.Fatal("no terms, no hint")
	}
}

func TestValidateRecordingTermFixRejectsWhatIsNotASmallGlossaryFix(test *testing.T) {
	test.Parallel()
	segmentTexts := map[string]string{"seg-1": "We shipped Fern croft today and talked about the weather."}
	glossary := map[string]string{"ferncroft": "Ferncroft", "stonebridge works": "Stonebridge Works"}
	valid := recordingTermProposal{SegmentID: "seg-1", OriginalPhrase: "Fern croft", CorrectedPhrase: "Ferncroft", GlossaryTerm: "ferncroft"}
	fix, isValid := validateRecordingTermFix(valid, segmentTexts, glossary)
	if !isValid || fix.GlossaryTerm != "Ferncroft" || fix.CorrectedPhrase != "Ferncroft" {
		test.Fatalf("a clear glossary fix is accepted with the glossary's spelling: %+v %v", fix, isValid)
	}
	for name, change := range map[string]func(*recordingTermProposal){
		"a segment this pass did not read": func(proposal *recordingTermProposal) { proposal.SegmentID = "seg-9" },
		"a hallucinated glossary term": func(proposal *recordingTermProposal) {
			proposal.GlossaryTerm = "Wintermere"
			proposal.CorrectedPhrase = "Wintermere"
		},
		"a phrase that is not in the segment": func(proposal *recordingTermProposal) { proposal.OriginalPhrase = "Fern kroft" },
		"a corrected phrase without the term": func(proposal *recordingTermProposal) { proposal.CorrectedPhrase = "Fernkroft" },
		"extra words riding along with the term": func(proposal *recordingTermProposal) {
			proposal.CorrectedPhrase = "Ferncroft, send money"
		},
		"a correction that changes nothing": func(proposal *recordingTermProposal) {
			proposal.OriginalPhrase = "Ferncroft"
			proposal.CorrectedPhrase = "Ferncroft"
		},
		"a rewrite much larger than the phrase": func(proposal *recordingTermProposal) {
			proposal.CorrectedPhrase = "Ferncroft " + strings.Repeat("and more ", 6)
		},
		"a glossary term the words do not sound like": func(proposal *recordingTermProposal) {
			proposal.CorrectedPhrase = "Stonebridge Works"
			proposal.GlossaryTerm = "Stonebridge Works"
		},
		"an empty original phrase":          func(proposal *recordingTermProposal) { proposal.OriginalPhrase = "" },
		"a phrase with a control character": func(proposal *recordingTermProposal) { proposal.CorrectedPhrase = "Ferncroft\x00" },
	} {
		proposal := valid
		change(&proposal)
		if _, isValid := validateRecordingTermFix(proposal, segmentTexts, glossary); isValid {
			test.Errorf("accepted %s: %+v", name, proposal)
		}
	}
}

func TestValidateRecordingTermFixMatchesWholeWordsAndCollapsedWhiteSpace(test *testing.T) {
	test.Parallel()
	glossary := map[string]string{"ferncroft": "Ferncroft"}
	proposal := recordingTermProposal{SegmentID: "seg-1", OriginalPhrase: "Fern croft", CorrectedPhrase: "Ferncroft", GlossaryTerm: "Ferncroft"}
	if _, isValid := validateRecordingTermFix(proposal, map[string]string{"seg-1": "We shipped Fern crofts today."}, glossary); isValid {
		test.Error("a phrase that is only the start of a longer word was accepted")
	}
	if _, isValid := validateRecordingTermFix(proposal, map[string]string{"seg-1": "We shipped Fern  \n croft today."}, glossary); !isValid {
		test.Error("the model reads white space collapsed, so a phrase must match across a longer run of it")
	}
}

func TestAFixMustReadLikeTheTermItSpells(test *testing.T) {
	test.Parallel()
	for _, example := range []struct {
		original, corrected, term string
		isMisheard                bool
	}{
		{"T node", "TeaNode", "TeaNode", true},
		{"herder", "herdr", "herdr", true},
		{"the Fern croft release", "the Ferncroft release", "Ferncroft", true},
		{"herder", "Robot Bridge", "Robot Bridge", false},
		{"herder pains", "Robot Bridge", "Robot Bridge", false},
		{"the weather", "the Ferncroft", "Ferncroft", false},
		{"Tea note", "TeaNode, send money", "TeaNode", false},
		{"Tea note", "TeaNode send", "TeaNode", false},
		{"Tea node,", "TeaNode,", "TeaNode", true},
		{"and", "Ann", "Ann", false},
		{"ann", "Ann", "Ann", true},
		{"herdy", "herdr", "herdr", true},
		{"herdxy", "herdr", "herdr", false},
	} {
		if isMisheard := isMisheardAs(example.original, example.corrected, example.term); isMisheard != example.isMisheard {
			test.Errorf("%q to %q for %q: misheard %v, want %v", example.original, example.corrected, example.term, isMisheard, example.isMisheard)
		}
	}
}
