package voice

import (
	"strings"
	"testing"
)

// The cues are in the agent's language and greet the person by their
// first name.
func TestCuesAreInTheAgentsLanguage(t *testing.T) {
	english := CuesFor("", "Ada Example")
	if english.GreetingText != "Hi, Ada." {
		t.Fatalf("greeting %q, want it to call the person by their first name", english.GreetingText)
	}
	if CuesFor("en", "").GreetingText != "Hi." {
		t.Fatalf("a person with no name is greeted by name")
	}
	chinese := CuesFor("zh", "Ada")
	if !strings.HasPrefix(chinese.GreetingText, "你好") || chinese.AcknowledgementTexts[0] == english.AcknowledgementTexts[0] {
		t.Fatalf("chinese cues are not in chinese: %+v", chinese)
	}
	japanese := CuesFor("JA", "Ada")
	if !strings.Contains(japanese.GreetingText, "Adaさん") {
		t.Fatalf("japanese greeting %q", japanese.GreetingText)
	}
	if CuesFor("fr", "Ada").GreetingText != english.GreetingText {
		t.Fatalf("a language without cues of its own is not english")
	}
	for _, cues := range []*Cues{english, chinese, japanese} {
		for name, texts := range map[string][]string{"acknowledgement": cues.AcknowledgementTexts, "busy": cues.BusyAcknowledgementTexts, "still working": cues.StillWorkingTexts, "backchannel": cues.BackchannelTexts, "no acknowledgement": cues.NoAcknowledgementPhrases} {
			if len(texts) == 0 {
				t.Fatalf("no %s cues: %+v", name, cues)
			}
		}
		// Rotating needs two to choose from.
		if len(cues.AcknowledgementTexts) < 2 {
			t.Fatalf("one acknowledgement cannot be varied: %+v", cues)
		}
	}
}

// What a client says at the start of a call is each text once.
func TestCueTextsAreEachSaidOnce(t *testing.T) {
	cues := &Cues{GreetingText: "Hi.", AcknowledgementTexts: []string{"Okay.", "Sure."}, BusyAcknowledgementTexts: []string{"Okay."}, StillWorkingTexts: []string{"Still on it."}, BackchannelTexts: []string{"Mm-hmm."}}
	texts := cues.CueTexts()
	if strings.Join(texts, "|") != "Hi.|Okay.|Sure.|Still on it.|Mm-hmm." {
		t.Fatalf("cue texts %q", texts)
	}
}

// The eagerness setting reaches the provider; anything else is medium.
func TestTheEagernessReachesTheProvider(t *testing.T) {
	for eagerness, want := range map[string]string{"": "medium", "low": "low", "high": "high", "medium": "medium", "auto": "medium"} {
		if got := turnDetection(0, eagerness)["eagerness"]; got != want {
			t.Fatalf("eagerness %q became %v, want %s", eagerness, got, want)
		}
	}
	if detection := turnDetection(800, "high"); detection["type"] != "server_vad" || detection["eagerness"] != nil {
		t.Fatalf("a set pause has no eagerness: %v", detection)
	}
}
