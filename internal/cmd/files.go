package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// ReadFileOrStdin reads a file, or standard input for "-".
func ReadFileOrStdin(file string) ([]byte, error) {
	if file == "-" {
		content, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("cannot read standard input: %w", err)
		}
		return content, nil
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", file, err)
	}
	return content, nil
}

// ReadLimitedFile reads at most limit bytes of a file.
func ReadLimitedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return io.ReadAll(io.LimitReader(file, limit))
}

// ReadValueOrStandardInput is a flag's value, or everything on standard
// input when the value is "-": a signature or an out-of-office message is
// usually a paragraph, and a paragraph belongs in a file rather than in
// shell quoting.
func ReadValueOrStandardInput(value string) (string, error) {
	if value != "-" {
		return value, nil
	}
	content, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("cannot read standard input: %w", err)
	}
	return withoutTrailingNewline(string(content)), nil
}

// withoutTrailingNewline drops the line ending a file ends with.
//
// The carriage return as well as the newline. The formats piped in here -- a
// vCard, an iCalendar file -- end every line with both by definition, so
// trimming only the newline left the last line as "END:VCARD\r" and the file
// was then refused as malformed: a correctly written file was the one thing
// this could not read.
func withoutTrailingNewline(content string) string {
	return strings.TrimRight(content, "\r\n")
}
