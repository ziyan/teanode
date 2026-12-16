package models

import (
	"sort"
	"time"
)

// AgentVoiceTurnTiming is where the time went in one spoken turn, as the
// client that played it measured it: from when the person stopped talking
// to when they heard the answer. A wait the client did not see (a turn
// that said nothing, a call that ended first) is nil.
type AgentVoiceTurnTiming struct {
	ID         string    `json:"id"`
	AgentID    string    `json:"agentId"`
	AgentRunID string    `json:"agentRunId"`
	Surface    string    `json:"surface"`
	CreatedAt  time.Time `json:"createdAt"`

	// TranscriptWaitMS: the person stopped talking, to the final
	// transcript. SendWaitMS: the transcript, to the turn having begun.
	// FirstWordsWaitMS: the turn having begun, to the answer's first words.
	// SpeechWaitMS: the first words, to the first of the answer heard.
	// AnswerWaitMS: the person stopped talking, to the first of the answer
	// heard. CueWaitMS: the person stopped talking, to the first sound the
	// client made by itself, nil when it made none.
	TranscriptWaitMS *int `json:"transcriptWaitMS,omitempty"`
	SendWaitMS       *int `json:"sendWaitMS,omitempty"`
	FirstWordsWaitMS *int `json:"firstWordsWaitMS,omitempty"`
	SpeechWaitMS     *int `json:"speechWaitMS,omitempty"`
	AnswerWaitMS     *int `json:"answerWaitMS,omitempty"`
	CueWaitMS        *int `json:"cueWaitMS,omitempty"`
}

// AgentVoiceTurnTimingKeptFor is how long a timing is kept.
const AgentVoiceTurnTimingKeptFor = 30 * 24 * time.Hour

// VoiceTurnTimingSummary is what a set of spoken turns' timings come to:
// for each wait, the median and the slowest tenth, over the turns that saw
// it.
type VoiceTurnTimingSummary struct {
	// Surface is the spoken surface the turns were on; empty for the
	// summary of every surface together.
	Surface   string `json:"surface"`
	TurnCount int    `json:"turnCount"`

	TranscriptWait VoiceWaitSummary `json:"transcriptWait"`
	SendWait       VoiceWaitSummary `json:"sendWait"`
	FirstWordsWait VoiceWaitSummary `json:"firstWordsWait"`
	SpeechWait     VoiceWaitSummary `json:"speechWait"`
	AnswerWait     VoiceWaitSummary `json:"answerWait"`
	CueWait        VoiceWaitSummary `json:"cueWait"`
}

// VoiceWaitSummary is one wait over a set of turns: how many saw it, the
// median, and the wait nine turns in ten were quicker than. Both are nil
// when no turn saw it.
type VoiceWaitSummary struct {
	SampleCount        int  `json:"sampleCount"`
	MedianMS           *int `json:"medianMS,omitempty" graphapi:"nullable"`
	NinetiethPercentMS *int `json:"ninetiethPercentMS,omitempty" graphapi:"nullable"`
}

// SummarizeVoiceTurnTimings sums up timings, all of them under surface
// "" and each spoken surface apart.
func SummarizeVoiceTurnTimings(timings []*AgentVoiceTurnTiming) (overall *VoiceTurnTimingSummary, bySurface []*VoiceTurnTimingSummary) {
	overall = summarizeVoiceTurnTimings("", timings)
	grouped := map[string][]*AgentVoiceTurnTiming{}
	var surfaces []string
	for _, timing := range timings {
		if _, seen := grouped[timing.Surface]; !seen {
			surfaces = append(surfaces, timing.Surface)
		}
		grouped[timing.Surface] = append(grouped[timing.Surface], timing)
	}
	sort.Strings(surfaces)
	for _, surfaceName := range surfaces {
		bySurface = append(bySurface, summarizeVoiceTurnTimings(surfaceName, grouped[surfaceName]))
	}
	return overall, bySurface
}

func summarizeVoiceTurnTimings(surfaceName string, timings []*AgentVoiceTurnTiming) *VoiceTurnTimingSummary {
	waitOf := func(pick func(*AgentVoiceTurnTiming) *int) VoiceWaitSummary {
		var waitsMS []int
		for _, timing := range timings {
			if waitMS := pick(timing); waitMS != nil {
				waitsMS = append(waitsMS, *waitMS)
			}
		}
		summary := VoiceWaitSummary{SampleCount: len(waitsMS)}
		if len(waitsMS) == 0 {
			return summary
		}
		sort.Ints(waitsMS)
		median := waitsMS[(len(waitsMS)-1)/2]
		ninetieth := waitsMS[(len(waitsMS)*9+9)/10-1]
		summary.MedianMS, summary.NinetiethPercentMS = &median, &ninetieth
		return summary
	}
	return &VoiceTurnTimingSummary{
		Surface:        surfaceName,
		TurnCount:      len(timings),
		TranscriptWait: waitOf(func(timing *AgentVoiceTurnTiming) *int { return timing.TranscriptWaitMS }),
		SendWait:       waitOf(func(timing *AgentVoiceTurnTiming) *int { return timing.SendWaitMS }),
		FirstWordsWait: waitOf(func(timing *AgentVoiceTurnTiming) *int { return timing.FirstWordsWaitMS }),
		SpeechWait:     waitOf(func(timing *AgentVoiceTurnTiming) *int { return timing.SpeechWaitMS }),
		AnswerWait:     waitOf(func(timing *AgentVoiceTurnTiming) *int { return timing.AnswerWaitMS }),
		CueWait:        waitOf(func(timing *AgentVoiceTurnTiming) *int { return timing.CueWaitMS }),
	}
}
