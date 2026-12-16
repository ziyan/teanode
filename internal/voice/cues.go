package voice

import (
	"strings"
)

// Cues are the few words a client of a call says by itself, in the agent's
// voice, without asking the model: a person on the other end of a phone
// fills the silences a model leaves. Each is said once at the start of a
// call (speakAnswer) and played from then on whenever it fits:
//
//   - GreetingText when the call connects, as somebody picking up says hello.
//   - AcknowledgementTexts when the person has finished and nothing of the
//     answer has been heard a moment later, the way a listener says "okay"
//     before thinking.
//   - BusyAcknowledgementTexts at once when the person speaks while the
//     agent is still working on what they said before: their words reach
//     the running turn, and this says they were heard.
//   - StillWorkingTexts when a turn has been working for a while and
//     nothing has been said for several seconds.
//   - BackchannelTexts quietly at a pause while the person talks at length.
//
// A turn whose words contain one of NoAcknowledgementPhrases (lowercase,
// matched as a part of the words) gets no acknowledgement: "okay" before
// "you're welcome" or "goodbye" sounds wrong.
type Cues struct {
	GreetingText             string   `json:"greetingText"`
	AcknowledgementTexts     []string `json:"acknowledgementTexts"`
	BusyAcknowledgementTexts []string `json:"busyAcknowledgementTexts"`
	StillWorkingTexts        []string `json:"stillWorkingTexts"`
	BackchannelTexts         []string `json:"backchannelTexts"`
	NoAcknowledgementPhrases []string `json:"noAcknowledgementPhrases"`
}

// CuesFor is the cues in the agent's language, "zh" and "ja" in their own
// words and English for anything else, greeting the person by personName
// (their first name where it has one, their name otherwise; no name when
// empty).
func CuesFor(language, personName string) *Cues {
	name := greetingName(personName)
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "zh":
		greeting := "你好。"
		if name != "" {
			greeting = "你好，" + name + "。"
		}
		return &Cues{
			GreetingText:             greeting,
			AcknowledgementTexts:     []string{"好的。", "嗯，好。", "行。", "没问题。"},
			BusyAcknowledgementTexts: []string{"收到。", "好，记下了。"},
			StillWorkingTexts:        []string{"还在弄，稍等。", "再等一下。"},
			BackchannelTexts:         []string{"嗯。", "嗯嗯。"},
			NoAcknowledgementPhrases: []string{"谢谢", "再见", "拜拜", "没事了"},
		}
	case "ja":
		greeting := "もしもし。"
		if name != "" {
			greeting = "もしもし、" + name + "さん。"
		}
		return &Cues{
			GreetingText:             greeting,
			AcknowledgementTexts:     []string{"はい。", "わかりました。", "了解です。", "ええ。"},
			BusyAcknowledgementTexts: []string{"承知しました。", "了解です、それも。"},
			StillWorkingTexts:        []string{"まだ作業中です。", "もう少々お待ちください。"},
			BackchannelTexts:         []string{"うん。", "ええ。"},
			NoAcknowledgementPhrases: []string{"ありがとう", "さようなら", "じゃあね", "バイバイ", "以上です"},
		}
	}
	greeting := "Hi."
	if name != "" {
		greeting = "Hi, " + name + "."
	}
	return &Cues{
		GreetingText:             greeting,
		AcknowledgementTexts:     []string{"Okay.", "Sure.", "Mm, okay.", "Alright.", "Right."},
		BusyAcknowledgementTexts: []string{"Got it.", "Okay, noted."},
		StillWorkingTexts:        []string{"Still on it.", "Bear with me a moment."},
		BackchannelTexts:         []string{"Mm-hmm.", "Uh-huh."},
		NoAcknowledgementPhrases: []string{"thank", "bye", "that's all", "that is all", "never mind", "nevermind"},
	}
}

// greetingName is what a greeting calls the person: the first word of a
// name written with spaces between its parts, the whole of one without.
func greetingName(personName string) string {
	fields := strings.Fields(personName)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// CueTexts is every text of the cues, each once: what a client has said
// at the start of a call.
func (self *Cues) CueTexts() []string {
	seen := map[string]bool{}
	var texts []string
	for _, group := range [][]string{{self.GreetingText}, self.AcknowledgementTexts, self.BusyAcknowledgementTexts, self.StillWorkingTexts, self.BackchannelTexts} {
		for _, text := range group {
			if text != "" && !seen[text] {
				seen[text] = true
				texts = append(texts, text)
			}
		}
	}
	return texts
}
