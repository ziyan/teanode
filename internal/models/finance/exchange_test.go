package finance

import (
	"testing"
)

func TestCrossRate(t *testing.T) {
	for _, testCase := range []struct {
		fromEuroRate string
		toEuroRate   string
		want         string
	}{
		// One dollar in yen: 160.50 / 1.1000.
		{"1.1000", "160.50", "145.9090909091"},
		// One yen in dollars.
		{"160.50", "1.1000", "0.0068535826"},
		// From the euro itself.
		{"1", "1.1000", "1.1000000000"},
		{"1.1", "1.1", "1.0000000000"},
	} {
		got, err := CrossRate(testCase.fromEuroRate, testCase.toEuroRate)
		if err != nil {
			t.Errorf("%s to %s: %v", testCase.fromEuroRate, testCase.toEuroRate, err)
			continue
		}
		if got != testCase.want {
			t.Errorf("%s to %s is %s, want %s", testCase.fromEuroRate, testCase.toEuroRate, got, testCase.want)
		}
	}
	for _, refused := range [][2]string{{"0", "1.1"}, {"1.1", "-2"}, {"abc", "1"}} {
		if _, err := CrossRate(refused[0], refused[1]); err == nil {
			t.Errorf("%v was accepted", refused)
		}
	}
}

func TestParseDecimal(t *testing.T) {
	for _, accepted := range []string{"0", "-1", "+1.5", "001.10", " 12.34 "} {
		if _, err := parseDecimal(accepted); err != nil {
			t.Errorf("%q refused: %v", accepted, err)
		}
	}
	for _, refused := range []string{"", "-", ".5", "5.", "1.2.3", "1e5", "--1", "+-1", "1,000", "0x10", "Inf"} {
		if _, err := parseDecimal(refused); err == nil {
			t.Errorf("%q accepted", refused)
		}
	}
	if got, err := CanonicalAmount("12.5"); err != nil || got != "12.5000" {
		t.Errorf("canonical 12.5 is %q %v", got, err)
	}
}
