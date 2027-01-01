package chat

import (
	"context"
	"fmt"
	"strconv"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/models"
)

func NewVoiceCommand() *cli.Command {
	return &cli.Command{
		Name:  "voice",
		Usage: "calls with your agent",
		Commands: []*cli.Command{
			{
				Name:   "timings",
				Usage:  "where the time went in your latest spoken turns, from when you stopped talking to hearing the answer: medians and the slowest tenth",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runAgentVoiceTimings,
			},
		},
	}
}

func runAgentVoiceTimings(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	timings, err := client.ReadAgentVoiceTimings(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(timings)
	}
	if timings == nil || timings.Overall == nil || timings.Overall.TurnCount == 0 {
		fmt.Println("No spoken turns measured yet: make a call and ask something.")
		return nil
	}
	summaries := append([]*models.VoiceTurnTimingSummary{timings.Overall}, timings.BySurface...)
	rows := [][]string{}
	for _, summary := range summaries {
		surfaceLabel := summary.Surface
		if surfaceLabel == "" {
			surfaceLabel = "(every surface)"
		}
		rows = append(rows, []string{
			surfaceLabel, strconv.Itoa(summary.TurnCount),
			formatVoiceWait(summary.TranscriptWait), formatVoiceWait(summary.SendWait),
			formatVoiceWait(summary.FirstWordsWait), formatVoiceWait(summary.SpeechWait),
			formatVoiceWait(summary.AnswerWait), formatVoiceWait(summary.CueWait),
		})
	}
	return cmd.PrintTable([]string{"SURFACE", "TURNS", "TRANSCRIPT", "SEND", "FIRST WORDS", "SPEECH", "ANSWER", "CUE"}, rows)
}

// formatVoiceWait is a wait as "median / slowest tenth" in milliseconds,
// or a dash when no turn saw it.
func formatVoiceWait(wait models.VoiceWaitSummary) string {
	if wait.MedianMS == nil || wait.NinetiethPercentMS == nil {
		return "-"
	}
	return fmt.Sprintf("%d / %d ms", *wait.MedianMS, *wait.NinetiethPercentMS)
}
