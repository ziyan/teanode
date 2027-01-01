package cmd_test

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/cmd/hook"
)

func TestHookInstallFindsTheLocalServer(test *testing.T) {
	cmd.LocalServerDatabase(test)
	home := test.TempDir()
	test.Setenv("HOME", home)
	test.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	var output bytes.Buffer
	command := &cli.Command{
		Name: "teanode",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "url"}, &cli.StringFlag{Name: "token"},
			&cli.StringFlag{Name: "profile"}, &cli.BoolFlag{Name: "insecure"},
			&cli.BoolFlag{Name: "read-only"},
		},
		Commands: []*cli.Command{hook.NewCommand()},
		Writer:   &output,
	}
	if err := command.Run(context.Background(), []string{"teanode", "hook", "install", "codex"}); err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(output.String(), "--profile local hook codex") {
		test.Fatalf("local profile was not installed: %q", output.String())
	}
}
