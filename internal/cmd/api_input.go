package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// SplitArgument separates a name from its text or JSON value.
func SplitArgument(pair string) (string, string, bool, error) {
	if name, value, ok := strings.Cut(pair, ":="); ok {
		return name, value, true, nil
	}
	name, value, ok := strings.Cut(pair, "=")
	if !ok {
		return "", "", false, fmt.Errorf("%q is not name=value; use name:=<json> for a number, list or object", pair)
	}
	return name, value, false, nil
}

// CoerceArgument reads a value as the type the schema declares, so that "first=10"
// arrives as a number rather than as the string "10".
func CoerceArgument(argument *client.Argument, value string) (any, error) {
	switch argument.Type.Named() {
	case "Int":
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s is %s, and %q is not a whole number", argument.Name, argument.Type.String(), value)
		}
		return number, nil
	case "Float":
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return nil, fmt.Errorf("%s is %s, and %q is not a number", argument.Name, argument.Type.String(), value)
		}
		return number, nil
	case "Boolean":
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("%s is %s, and %q is not true or false", argument.Name, argument.Type.String(), value)
		}
		return parsed, nil
	}

	// An input object or a list cannot be written as plain text, and saying so
	// is more useful than sending a string the server will reject.
	if argument.Type.Kind == "LIST" || (argument.Type.Kind == "NON_NULL" && argument.Type.OfType != nil && argument.Type.OfType.Kind == "LIST") {
		return nil, fmt.Errorf("%s is %s; pass it as %s:=<json>", argument.Name, argument.Type.String(), argument.Name)
	}
	return value, nil
}

// Introspect reads the schema used by API and settings commands.
func Introspect(ctx context.Context, command *cli.Command) (*client.Schema, error) {
	connection, err := OpenClient(command)
	if err != nil {
		return nil, err
	}
	schema, err := client.Introspect(ctx, connection)
	if err != nil {
		return nil, describeError(command, err)
	}
	return schema, nil
}
