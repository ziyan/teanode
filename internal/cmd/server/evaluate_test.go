package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEvaluateScenarioFailureKeepsCommandLineText(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	modelsFile := filepath.Join(directory, "models.yaml")
	scenarioFile := filepath.Join(directory, "scenario.json")
	if err := os.WriteFile(modelsFile, []byte("{}\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(scenarioFile, []byte(`{"steps":[{}]}`), 0o600); err != nil {
		test.Fatal(err)
	}
	for _, arguments := range [][]string{
		{"evaluate", "scenario", "--models", modelsFile, "--output", directory, scenarioFile},
		{"evaluate", "ask-again", "--models", modelsFile, "--runs", directory, "--label", "again", scenarioFile},
	} {
		err := NewEvaluateCommand().Run(test.Context(), arguments)
		expected := "1 of 1 scenarios failed:\n" + scenarioFile + ": step 1 needs an id of its own"
		if err == nil || err.Error() != expected {
			test.Fatalf("%s error = %v, want %q", arguments[1], err, expected)
		}
	}
}
