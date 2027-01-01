package chat

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
)

// Sending yourself a file in your main chat, the conversation the dashboard
// and the phone open on, or as a card of your feed: a chart a script drew, a
// recording of the screen, a report. The phone is told either way.

func NewSendFileCommand() *cli.Command {
	return &cli.Command{
		Name:      "send-file",
		Usage:     "send yourself a file in your main chat, where the dashboard and the phone open, or with --to feed as a card of your feed, and have the phone tell you; a page or a PDF opens in place, a picture or a video plays",
		ArgsUsage: "<file> [file...]",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "caption", Usage: "a line to send with the file; with several files, with each"},
			&cli.StringFlag{Name: "type", Usage: "the file's type, such as text/html; the name's extension by default"},
			&cli.StringFlag{Name: "to", Value: "main_chat", Usage: "where it goes: main_chat, or feed for a card of your feed that shows it, which Discuss brings into the main chat"},
		},
		Action: runAgentSendFile,
	}
}

func runAgentSendFile(ctx context.Context, command *cli.Command) error {
	paths := command.Args().Slice()
	if len(paths) == 0 {
		return fmt.Errorf("which file? give its path")
	}
	send, sentTo := client.SendAgentFileToMainChat, "your main chat"
	switch strings.TrimSpace(command.String("to")) {
	case "main_chat", "":
	case "feed":
		send, sentTo = client.SendAgentFileToFeed, "your feed"
	default:
		return fmt.Errorf("%q is not main_chat or feed", command.String("to"))
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := filepath.Base(path)
		if _, err := send(ctx, connection, name, strings.TrimSpace(command.String("type")), strings.TrimSpace(command.String("caption")), content); err != nil {
			return cmd.Describe(command, err)
		}
		_, _ = fmt.Fprintf(command.Writer, "%s: sent to %s\n", name, sentTo)
	}
	return nil
}
