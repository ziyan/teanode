//go:build darwin

package computer

import (
	"os"
	"syscall"
	"time"
)

func fileCreationTime(_ string, fileInfo os.FileInfo) *time.Time {
	fileStatus, hasFileStatus := fileInfo.Sys().(*syscall.Stat_t)
	if !hasFileStatus || (fileStatus.Birthtimespec.Sec == 0 && fileStatus.Birthtimespec.Nsec == 0) {
		return nil
	}
	createdAt := time.Unix(fileStatus.Birthtimespec.Sec, fileStatus.Birthtimespec.Nsec).UTC()
	return &createdAt
}
