package cmd

import (
	"fmt"
	"io"
	"strings"

	"github.com/urfave/cli/v3"
)

// ReadAgentValue reads a dash from the command input.
func ReadAgentValue(command *cli.Command, value string) (string, error) {
	if value == "-" {
		content, err := io.ReadAll(command.Reader)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(content)), nil
	}
	return value, nil
}

func readValue(command *cli.Command, value string) (string, error) {
	return ReadAgentValue(command, value)
}

// Plural formats a count with its singular or plural label.
func Plural(count int, one, many string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, one)
	}
	return fmt.Sprintf("%d %s", count, many)
}

func plural(count int, one, many string) string { return Plural(count, one, many) }

// CommaList trims each item and drops empty entries.
func CommaList(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	if items == nil {
		items = []string{}
	}
	return items
}
