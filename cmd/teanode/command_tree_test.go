package main

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

var updateGolden = flag.Bool("update", false, "rewrite the command tree golden file")

func TestCommandTree(test *testing.T) {
	// Use the same environment hint syntax on every platform.
	test.Setenv("PSHOME", "test")
	root := newCommand()
	err := root.Walk(func(command *cli.Command) error {
		for _, flag := range command.Flags {
			for _, variable := range flag.(cli.DocGenerationFlag).GetEnvVars() {
				test.Setenv(variable, "")
			}
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	root.Version = "development"
	var help bytes.Buffer
	root.Writer = &help

	// Running help sets up parents, inherited flags and built-in commands.
	if err := root.Run(test.Context(), []string{root.Name, "--help"}); err != nil {
		test.Fatal(err)
	}

	const path = "testdata/command_tree.golden"
	const updateHint = "For an intentional CLI change, run go test ./cmd/teanode -run '^TestCommandTree$' -update"
	expected, err := os.ReadFile(path)
	if err != nil && !*updateGolden {
		test.Fatalf("%v\n%s", err, updateHint)
	}
	var tree strings.Builder
	remaining := string(expected)
	err = root.Walk(func(command *cli.Command) error {
		lineage := command.Lineage()
		if command != root {
			help.Reset()
			if err := cli.ShowCommandHelp(test.Context(), lineage[1], command.Name); err != nil {
				return err
			}
		}

		var row strings.Builder
		row.WriteString(strings.Repeat("  ", len(lineage)-1))
		row.WriteString(command.Name + " ")
		fmt.Fprintf(&help, "\n%q aliases=%q hidden=%t default=%q action=%t before=%t after=%t\n",
			command.FullName(), command.Aliases, command.Hidden, command.DefaultCommand,
			command.Action != nil, command.Before != nil, command.After != nil)
		for _, flag := range command.Flags {
			documentation := flag.(cli.DocGenerationFlag)
			fmt.Fprintf(&help, "%q %T default=%q required=%t local=%t visible=%t usage=%q\n",
				flag.Names(), flag.Get(), documentation.GetValue(), flag.(cli.RequiredFlag).IsRequired(),
				flag.(cli.LocalFlag).IsLocal(), flag.(cli.VisibleFlag).IsVisible(), documentation.GetUsage())
			fmt.Fprintf(&row, "%s ", strings.Join(flag.Names(), "/"))
		}
		fmt.Fprintf(&row, "%x\n", sha256.Sum256(help.Bytes()))
		if *updateGolden {
			tree.WriteString(row.String())
			return nil
		}
		var matches bool
		remaining, matches = strings.CutPrefix(remaining, row.String())
		if !matches {
			expectedRow, _, _ := strings.Cut(remaining, "\n")
			test.Fatalf("%s: got %q, want %q\n%s\n%s", command.FullName(), row.String(), expectedRow+"\n", help.String(), updateHint)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	if *updateGolden {
		if err := os.WriteFile(path, []byte(tree.String()), 0o644); err != nil {
			test.Fatal(err)
		}
	} else if remaining != "" {
		test.Fatalf("missing commands at the end of the tree\n%s", updateHint)
	}
}
