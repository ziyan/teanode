package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// CodingPlaceAt describes the checkout for memory commands and hooks.
func CodingPlaceAt(ctx context.Context, command *cli.Command, directory, sessionId string) *client.AgentCodingPlace {
	return codingPlaceAt(ctx, command, directory, sessionId)
}

// ComputerNameOf returns the attached computer name for the command.
func ComputerNameOf(command *cli.Command) string {
	return computerNameOf(command)
}
