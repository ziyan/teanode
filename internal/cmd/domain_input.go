package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// RequireDomain resolves a domain name to the configured domain, with an error
// that lists what there is when it is not one of them.
func RequireDomain(ctx context.Context, command *cli.Command, connection *client.Client, name string) (*client.Domain, error) {
	domain, err := client.FindDomain(ctx, connection, name)
	if err != nil {
		return nil, describeError(command, err)
	}
	if domain != nil {
		return domain, nil
	}

	domains, err := client.ListDomains(ctx, connection)
	if err != nil {
		return nil, err
	}
	if len(domains) == 0 {
		return nil, fmt.Errorf("%q is not a configured domain, and no domains are configured yet", name)
	}
	names := make([]string, 0, len(domains))
	for _, candidate := range domains {
		names = append(names, candidate.Domain)
	}
	return nil, fmt.Errorf("%q is not a configured domain; there is %s", name, joinNames(names))
}

func joinNames(names []string) string {
	switch len(names) {
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	default:
		return fmt.Sprintf("%s and %d others", names[0], len(names)-1)
	}
}

// SplitList reads a comma separated flag, dropping blanks, so that a trailing
// comma is not an entry.
func SplitList(value string) []string {
	items := make([]string, 0)
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func splitList(value string) []string {
	return SplitList(value)
}
