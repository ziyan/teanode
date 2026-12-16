package client

import (
	"context"

	"github.com/ziyan/teanode/internal/models"
)

// DocumentReadAgentVoiceTimings reads where the time went in the latest
// spoken turns.
const DocumentReadAgentVoiceTimings = `query { ReadAgentVoiceTimings { overall { surface turnCount transcriptWait { sampleCount medianMS ninetiethPercentMS } sendWait { sampleCount medianMS ninetiethPercentMS } firstWordsWait { sampleCount medianMS ninetiethPercentMS } speechWait { sampleCount medianMS ninetiethPercentMS } answerWait { sampleCount medianMS ninetiethPercentMS } cueWait { sampleCount medianMS ninetiethPercentMS } } bySurface { surface turnCount transcriptWait { sampleCount medianMS ninetiethPercentMS } sendWait { sampleCount medianMS ninetiethPercentMS } firstWordsWait { sampleCount medianMS ninetiethPercentMS } speechWait { sampleCount medianMS ninetiethPercentMS } answerWait { sampleCount medianMS ninetiethPercentMS } cueWait { sampleCount medianMS ninetiethPercentMS } } } }`

// AgentVoiceTimings sums up the latest spoken turns' timings, all of them
// and by surface.
type AgentVoiceTimings struct {
	Overall   *models.VoiceTurnTimingSummary   `json:"overall"`
	BySurface []*models.VoiceTurnTimingSummary `json:"bySurface"`
}

// ReadAgentVoiceTimings is where the time went in the caller's agent's
// latest spoken turns.
func ReadAgentVoiceTimings(ctx context.Context, connection *Client) (*AgentVoiceTimings, error) {
	var result struct {
		ReadAgentVoiceTimings *AgentVoiceTimings `json:"ReadAgentVoiceTimings"`
	}
	if err := connection.Execute(ctx, DocumentReadAgentVoiceTimings, nil, &result); err != nil {
		return nil, err
	}
	return result.ReadAgentVoiceTimings, nil
}
