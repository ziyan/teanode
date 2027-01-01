package cmd

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// hookGitWait is how long asking git about the checkout may take: a
// checkout on a slow disk is not worth holding a prompt for.
const hookGitWait = 2 * time.Second

// CodingPlaceAt is a directory on this computer and what git says about
// the checkout it is in: its remotes, its commit and its top directory.
// The server finds a checkout this computer never profiled by its remote,
// since another computer's checkout at the same path may be another
// repository, or this one at another commit.
func CodingPlaceAt(ctx context.Context, command *cli.Command, directory, sessionId string) *client.AgentCodingPlace {
	home, _ := os.UserHomeDir()
	place := &client.AgentCodingPlace{Directory: directory, ComputerName: ComputerNameOf(command), HomeDirectory: home, SessionID: sessionId, PaneID: OwnSession()}
	gitContext, cancel := context.WithTimeout(ctx, hookGitWait)
	defer cancel()
	git := func(arguments ...string) string {
		output, err := exec.CommandContext(gitContext, "git", append([]string{"-C", directory}, arguments...)...).Output()
		if err != nil {
			return ""
		}
		return string(output)
	}
	// A line each, not a word each: a checkout's path may have a space in it.
	if lines := strings.Split(strings.TrimRight(git("rev-parse", "--show-toplevel", "HEAD"), "\n"), "\n"); len(lines) == 2 {
		place.CheckoutRoot, place.Head = lines[0], lines[1]
	}
	// With -z each entry is the key, a newline and the value, ended by a
	// NUL, so a value is read whole whatever it holds.
	// Origin first: the server takes the first remote it knows as the
	// checkout's repository, and another remote may be a different one.
	for _, entry := range strings.Split(git("config", "-z", "--get-regexp", `^remote\..*\.url$`), "\x00") {
		if key, remote, isEntry := strings.Cut(entry, "\n"); isEntry && remote != "" {
			if key == "remote.origin.url" {
				place.RemoteURLs = append([]string{remote}, place.RemoteURLs...)
			} else {
				place.RemoteURLs = append(place.RemoteURLs, remote)
			}
		}
	}
	return place
}

// ComputerNameOf returns the attached computer name for the command.
func ComputerNameOf(command *cli.Command) string {
	if name := strings.TrimSpace(command.String("computer")); name != "" {
		return name
	}
	name, _ := os.Hostname()
	return name
}
