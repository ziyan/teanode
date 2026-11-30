package models

import (
	"strings"
	"testing"
)

func ruleWithCondition(condition MailboxRuleCondition) *MailboxRule {
	return &MailboxRule{Name: "Sort", Conditions: []MailboxRuleCondition{condition}, Actions: []MailboxRuleAction{{Kind: "markRead"}}}
}

// A pattern written with doubled backslashes asks for a backslash in front of
// every dot, which no address has, so the rule would silently never match.
func TestRuleRefusesAnAddressPatternThatNeedsABackslash(test *testing.T) {
	for _, pattern := range []string{
		`^(.*<)?no_reply@mail\\.example\\.com>?$`,
		`^news@example\\.net$`,
		`news\\`,
		`(news@example\\.net)+`,
		`(a@example\\.net){2}`,
		`[\\]`,
		`^(news\\|sales\\)@example\\.org$`,
	} {
		for _, condition := range []MailboxRuleCondition{
			{Field: "from", Operator: "matches", Value: pattern},
			{Field: "to", Operator: "matches", Value: pattern},
			{Field: "header", Header: "Reply-To", Operator: "matches", Value: pattern},
		} {
			err := ruleWithCondition(condition).Validate()
			if err == nil || !strings.Contains(err.Error(), "escaped twice") {
				test.Fatalf("%+v: err=%v", condition, err)
			}
		}
	}
}

func TestRuleAcceptsAnAddressPatternThatCanMatch(test *testing.T) {
	for _, pattern := range []string{
		`^(.*<)?no_reply@mail\.example\.com>?$`,
		`^(.*<)?no_reply@mail[.]example[.]com>?$`,
		`^\s*news@example\.net\s*$`,
		`^news@example\.net(\\)?$`,
		`^(news\\|sales)@example\.org$`,
		`(news@example\.net)*`,
		`(?:\\)?news@example\.net`,
	} {
		condition := MailboxRuleCondition{Field: "from", Operator: "matches", Value: pattern}
		if err := ruleWithCondition(condition).Validate(); err != nil {
			test.Fatalf("%q: %v", pattern, err)
		}
	}
}

// Only a pattern over addresses is held to it: a subject or another header
// may well contain a backslash, and a line break in a header is not one.
func TestRuleAllowsABackslashWhereTextMayHaveOne(test *testing.T) {
	for _, condition := range []MailboxRuleCondition{
		{Field: "subject", Operator: "matches", Value: `C:\\temp`},
		{Field: "header", Header: "X-Note", Operator: "matches", Value: `a\\b`},
		{Field: "header", Header: "X-Note", Operator: "matches", Value: `first\r\nsecond`},
		{Field: "header", Header: "Reply-To", Operator: "matches", Value: `first\r\nsecond`},
		{Field: "from", Operator: "contains", Value: `a\\b`},
	} {
		if err := ruleWithCondition(condition).Validate(); err != nil {
			test.Fatalf("%+v: %v", condition, err)
		}
	}
}
