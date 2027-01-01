package cmd

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// What install puts beside the hooks: a skill that says how a session works in
// a team, for coding agents, and for Claude Code a status line, which is the only
// place it says how much of its plan is used.

//go:embed skill/teanode-team.md
var teamSkill []byte

// teamSkillMark is the line by which an installed skill is known as TeaNode's.
var teamSkillMark = []byte(`Installed by "teanode hook install"`)

// skillFileOf is where a tool looks for the skill.
func skillFileOf(tool string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	directory := ".claude"
	if tool == "codex" {
		directory = ".agents"
	} else if tool == "antigravity" {
		directory = filepath.Join(".gemini", "antigravity-cli")
	}
	return filepath.Join(home, directory, "skills", "teanode-team", "SKILL.md"), nil
}

// installTeamSkill writes the skill, and leaves one alone that somebody wrote
// or changed for themselves.
func installTeamSkill(tool string) (string, error) {
	file, err := skillFileOf(tool)
	if err != nil {
		return "", err
	}
	existing, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err == nil && !bytes.Contains(existing, teamSkillMark) {
		return "", fmt.Errorf("%s is not TeaNode's, so it is left as it is", file)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", err
	}
	return file, os.WriteFile(file, teamSkill, 0o644)
}

func uninstallTeamSkill(tool string) error {
	file, err := skillFileOf(tool)
	if err != nil {
		return err
	}
	existing, err := os.ReadFile(file)
	if err != nil || !bytes.Contains(existing, teamSkillMark) {
		return nil
	}
	if err := os.Remove(file); err != nil {
		return err
	}
	// Only when nothing else is in it.
	_ = os.Remove(filepath.Dir(file))
	return nil
}

// isTeaNodeStatusLine says a status line command is the one install wrote.
func isTeaNodeStatusLine(statusCommand string) bool {
	return isTeaNodeHook(statusCommand, "status-line")
}

// setStatusLine gives Claude Code TeaNode's status line when it has none, or
// takes TeaNode's away with an empty command. It says whether another one is
// there, which is left as it is.
func setStatusLine(statusCommand string) (isOther bool, err error) {
	file, err := hookFileOf("claude-code")
	if err != nil {
		return false, err
	}
	err = editSettingsFile(file, func(settings map[string]any) {
		if existing, isSet := settings["statusLine"]; isSet {
			fields, _ := existing.(map[string]any)
			words, _ := fields["command"].(string)
			if !isTeaNodeStatusLine(words) {
				isOther = true
				return
			}
		}
		if statusCommand == "" {
			delete(settings, "statusLine")
			return
		}
		settings["statusLine"] = map[string]any{"type": "command", "command": statusCommand}
	})
	return isOther, err
}

// statusLineInput is what Claude Code writes on a status line's standard input,
// of which this reads the model and the plan's limits.
type statusLineInput struct {
	Model struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
	RateLimits json.RawMessage `json:"rate_limits"`
}

type statusLineLimits struct {
	FiveHour *statusLineLimit `json:"five_hour"`
	SevenDay *statusLineLimit `json:"seven_day"`
}

type statusLineLimit struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
}

func newHookStatusLineCommand() *cli.Command {
	return &cli.Command{
		Name:  "status-line",
		Usage: "Claude Code's status line: prints the model and how much of the plan is used, and keeps that for teanode team",
		Description: "Claude Code says how much of its plan is used only to its status line. This keeps the last of it in\n" +
			"~/.cache/claude-plan-usage.json, where the program on this computer reads it. A status line of your\n" +
			"own can go on doing its work: have it write the same file, {\"observedAt\": <seconds>, \"rateLimits\": <rate_limits>}.",
		Action: func(ctx context.Context, command *cli.Command) error {
			// Whatever goes wrong, a status line never fails: it is only empty.
			if line, err := statusLine(os.Stdin, time.Now()); err == nil {
				_, _ = fmt.Fprintln(command.Root().Writer, line)
			}
			return nil
		},
	}
}

func statusLine(input io.Reader, now time.Time) (string, error) {
	var said statusLineInput
	if err := json.NewDecoder(input).Decode(&said); err != nil {
		return "", err
	}
	parts := []string{}
	if said.Model.DisplayName != "" {
		parts = append(parts, said.Model.DisplayName)
	}
	var limits statusLineLimits
	if len(said.RateLimits) > 0 && json.Unmarshal(said.RateLimits, &limits) == nil && (limits.FiveHour != nil || limits.SevenDay != nil) {
		if err := keepPlanUsage(said.RateLimits, now); err != nil {
			logHook("cannot keep how much of the plan is used: %s", err)
		}
		if limits.FiveHour != nil {
			parts = append(parts, fmt.Sprintf("5 h %.0f%% used", limits.FiveHour.UsedPercentage))
		}
		if limits.SevenDay != nil {
			parts = append(parts, fmt.Sprintf("week %.0f%% used", limits.SevenDay.UsedPercentage))
		}
	}
	return strings.Join(parts, " · "), nil
}

// keepPlanUsage writes the limits for the program on this computer, which reads
// them for the account they are of. Sessions write at once, so each writes a
// file of its own and moves it in place.
func keepPlanUsage(rateLimits json.RawMessage, now time.Time) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(map[string]any{"observedAt": now.Unix(), "rateLimits": rateLimits})
	if err != nil {
		return err
	}
	directory := filepath.Join(home, ".cache")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, "claude-plan-usage.*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), filepath.Join(directory, "claude-plan-usage.json"))
}
