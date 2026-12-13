//go:build !linux && !darwin

package computer

import (
	"os"
	"time"
)

func fileCreationTime(string, os.FileInfo) *time.Time {
	return nil
}
