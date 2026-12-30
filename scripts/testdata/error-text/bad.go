package errortext

import "fmt"

func render(err error) string {
	return fmt.Sprintf("failed: %s", err) + err.Error()
}
