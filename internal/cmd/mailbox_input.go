package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// MailboxFlag selects a mailbox by name or identifier.
func MailboxFlag() cli.Flag {
	return &cli.StringFlag{
		Name:  "mailbox",
		Usage: "which mailbox, by name or identifier; needed only when you have more than one",
	}
}

// RequireMailbox is the mailbox a command acts on: the one named, or the
// only one there is. Somebody with several and no --mailbox is shown the
// names rather than a guess.
func RequireMailbox(ctx context.Context, command *cli.Command, connection *client.Client) (*client.MailboxView, error) {
	views, err := client.ListMailboxes(ctx, connection)
	if err != nil {
		return nil, describeError(command, err)
	}
	if len(views) == 0 {
		// The console is not an account, so it owns no mailbox; saying "this
		// account has no mailbox" there reads as though something is broken.
		if connection.URL() == "" || strings.HasPrefix(connection.URL(), "http://127.0.0.1") {
			return nil, fmt.Errorf("a mailbox belongs to an account, and the console is not one; " +
				"sign in with 'teanode auth login --url https://…' to reach yours")
		}
		return nil, fmt.Errorf("this account has no mailbox")
	}
	wanted := strings.TrimSpace(command.String("mailbox"))
	if wanted == "" {
		if len(views) == 1 {
			return views[0], nil
		}
		names := make([]string, 0, len(views))
		for _, view := range views {
			names = append(names, view.Mailbox.Name)
		}
		return nil, usage(fmt.Sprintf("which mailbox? this account has %s; name one with --mailbox", strings.Join(names, ", ")))
	}
	for _, view := range views {
		if view.Mailbox.ID == wanted || strings.EqualFold(view.Mailbox.Name, wanted) {
			return view, nil
		}
	}
	return nil, fmt.Errorf("no mailbox called %q", wanted)
}

// ParseMailboxCondition reads one --when. A condition is field:operator:value, and
// a header condition names the header between the two:
// header:List-Id:contains:golang. The fields that ask nothing of a value —
// sender-known, needs-reply, any — are written alone.
func ParseMailboxCondition(specification string) (client.MailboxRuleCondition, error) {
	parts := strings.Split(specification, ":")
	field := strings.TrimSpace(parts[0])
	switch field {
	case "sender-known", "needs-reply", "any":
		if len(parts) != 1 {
			return client.MailboxRuleCondition{}, fmt.Errorf("%q takes nothing after it: write --when %s", field, field)
		}
		return client.MailboxRuleCondition{Field: field}, nil
	case "from", "to", "subject", "score", "category", "priority":
		if len(parts) < 3 {
			return client.MailboxRuleCondition{}, fmt.Errorf("%q is not a condition; write field:operator:value, as in from:contains:@github.com", specification)
		}
		condition := client.MailboxRuleCondition{
			Field:    field,
			Operator: strings.TrimSpace(parts[1]),
			Value:    strings.Join(parts[2:], ":"),
		}
		return condition, validateOperator(condition)
	case "header":
		if len(parts) < 4 {
			return client.MailboxRuleCondition{}, fmt.Errorf("%q is not a header condition; write header:Name:operator:value, as in header:List-Id:contains:golang", specification)
		}
		condition := client.MailboxRuleCondition{
			Field:    field,
			Header:   strings.TrimSpace(parts[1]),
			Operator: strings.TrimSpace(parts[2]),
			Value:    strings.Join(parts[3:], ":"),
		}
		return condition, validateOperator(condition)
	default:
		return client.MailboxRuleCondition{}, fmt.Errorf("%q is not a field; use from, to, subject, header, score, sender-known, category, priority, needs-reply or any", field)
	}
}

func validateOperator(condition client.MailboxRuleCondition) error {
	switch condition.Operator {
	case "contains", "equals", "matches":
		// A score is a number, and text operators never match one.
		if condition.Field == "score" {
			return fmt.Errorf("a score is compared with above or below, not %q", condition.Operator)
		}
		return nil
	case "above", "below":
		if condition.Field != "score" {
			return fmt.Errorf("%q compares numbers, and %s is text: use contains, equals or matches",
				condition.Operator, condition.Field)
		}
		return nil
	default:
		return fmt.Errorf("%q is not an operator; use contains, equals, matches, above or below", condition.Operator)
	}
}
