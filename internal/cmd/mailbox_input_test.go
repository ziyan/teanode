package cmd

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/client"
)

// A condition is written the way a person would say it: what to look at, how
// to compare it, and what to. The parser is what stands between that and the
// shape the server takes.
func TestParseConditionReadsWhatAPersonWrites(test *testing.T) {
	test.Parallel()

	cases := []struct {
		written string
		want    client.MailboxRuleCondition
	}{
		{"from:contains:@github.com", client.MailboxRuleCondition{Field: "from", Operator: "contains", Value: "@github.com"}},
		{"subject:equals:Re: hello", client.MailboxRuleCondition{Field: "subject", Operator: "equals", Value: "Re: hello"}},
		{"score:above:5", client.MailboxRuleCondition{Field: "score", Operator: "above", Value: "5"}},
		{"header:List-Id:contains:golang", client.MailboxRuleCondition{Field: "header", Header: "List-Id", Operator: "contains", Value: "golang"}},
		{"sender-known", client.MailboxRuleCondition{Field: "sender-known"}},
		{"any", client.MailboxRuleCondition{Field: "any"}},
	}
	for _, expectation := range cases {
		got, err := ParseMailboxCondition(expectation.written)
		if err != nil {
			test.Errorf("parseCondition(%q): %s", expectation.written, err)
			continue
		}
		if got != expectation.want {
			test.Errorf("parseCondition(%q) = %+v, want %+v", expectation.written, got, expectation.want)
		}
	}
}

// And what is not a condition says so, naming what may be written instead.
func TestParseConditionRefusesWhatIsNotOne(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"nonsense:contains:x":     "not a field",
		"from:starts-with:ada":    "not an operator",
		"from:contains":           "not a condition",
		"header:List-Id:contains": "not a header condition",
		"any:contains:x":          "takes nothing after it",
	}
	for written, wanted := range cases {
		_, err := ParseMailboxCondition(written)
		if err == nil {
			test.Errorf("parseCondition(%q) was accepted", written)
			continue
		}
		if !strings.Contains(err.Error(), wanted) {
			test.Errorf("parseCondition(%q) said %q, want it to mention %q", written, err, wanted)
		}
	}
}
