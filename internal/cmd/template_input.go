package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// RequireTemplate resolves a template by the name it has within a domain.
func RequireTemplate(ctx context.Context, connection *client.Client, domain *client.Domain, name string) (*client.Template, error) {
	template, err := client.GetTemplateByName(ctx, connection, domain.ID, name)
	if err != nil {
		return nil, err
	}
	if template == nil {
		return nil, fmt.Errorf("%s has no template called %q; 'teanode template list %s' shows them", domain.Domain, name, domain.Domain)
	}
	return template, nil
}

// ReadVariables merges --variables (a JSON object, inline or in a file) with
// each --variable name=value, the latter winning.
func ReadVariables(command *cli.Command) (map[string]any, error) {
	variables := map[string]any{}
	if encoded := strings.TrimSpace(command.String("variables")); encoded != "" {
		content := []byte(encoded)
		if !strings.HasPrefix(encoded, "{") {
			read, err := ReadFileOrStdin(encoded)
			if err != nil {
				return nil, err
			}
			content = read
		}
		if err := json.Unmarshal(content, &variables); err != nil {
			return nil, fmt.Errorf("--variables is not a JSON object: %w", err)
		}
	}
	for _, pair := range command.StringSlice("variable") {
		name, value, found := strings.Cut(pair, "=")
		if !found {
			return nil, fmt.Errorf("%q is not name=value", pair)
		}
		variables[name] = value
	}
	if len(variables) == 0 {
		return nil, nil
	}
	return variables, nil
}

// PrintRendered shows a rendering: the subject and text by default, the HTML
// with --html, everything with --json.
func PrintRendered(command *cli.Command, rendered *client.Rendered) error {
	if command.Bool("json") {
		return PrintJSON(rendered)
	}
	if command.Bool("html") {
		fmt.Println(rendered.HTMLContent)
		return nil
	}
	if rendered.Subject != "" {
		fmt.Printf("Subject: %s\n\n", rendered.Subject)
	}
	fmt.Println(rendered.TextContent)
	return nil
}
