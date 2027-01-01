package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestCommandTree(test *testing.T) {
	// Use the same environment hint syntax on every platform.
	test.Setenv("PSHOME", "test")
	root := newCommand()
	for _, flag := range root.Flags {
		for _, variable := range flag.(cli.DocGenerationFlag).GetEnvVars() {
			test.Setenv(variable, "")
		}
	}
	root.Version = "development"
	var help bytes.Buffer
	root.Writer = &help

	// Running help sets up parents, inherited flags and built-in commands.
	if err := root.Run(test.Context(), []string{root.Name, "--help"}); err != nil {
		test.Fatal(err)
	}

	expected, err := os.ReadFile("testdata/command_tree.golden")
	if err != nil {
		test.Fatal(err)
	}
	remaining := string(expected)
	err = root.Walk(func(command *cli.Command) error {
		lineage := command.Lineage()
		if command != root {
			help.Reset()
			if err := cli.ShowCommandHelp(test.Context(), lineage[1], command.Name); err != nil {
				return err
			}
		}

		// Keep external program names and examples out of the fixture.
		var row strings.Builder
		row.WriteString(strings.Repeat("  ", len(lineage)-1))
		if len(lineage) <= 2 {
			row.WriteString(command.Name + " ")
		}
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
		var matches bool
		remaining, matches = strings.CutPrefix(remaining, row.String())
		if !matches {
			expectedRow, _, _ := strings.Cut(remaining, "\n")
			test.Fatalf("%s: got %q, want %q\n%s", command.FullName(), row.String(), expectedRow+"\n", help.String())
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	if remaining != "" {
		test.Fatal("missing commands at the end of the tree")
	}
}
