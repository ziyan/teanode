package computer

import (
	"sort"
	"strings"
	"time"
)

// processorReading is the processor's time as last read, which a use in
// percent is the difference of two of.
type processorReading struct {
	busy, total uint64
	readAt      time.Time
	usedPercent *float64
}

// processorSample is how long is waited between two readings when the last
// one is too old to say how busy the processor is now.
const processorSample = 250 * time.Millisecond

// used is how busy the processor was since the last look, or over a quarter of
// a second when that was long ago.
func (self *processorReading) used(now time.Time) *float64 {
	busy, total, isKnown := readProcessorTime()
	if !isKnown {
		return nil
	}
	if self.total == 0 || now.Sub(self.readAt) > 2*time.Minute || total < self.total {
		self.busy, self.total = busy, total
		time.Sleep(processorSample)
		busy, total, _ = readProcessorTime()
		now = now.Add(processorSample)
	} else if now.Sub(self.readAt) < time.Second {
		// Too close together to say more than the last look did.
		return self.usedPercent
	}
	if total > self.total && busy >= self.busy {
		percent := 100 * float64(busy-self.busy) / float64(total-self.total)
		self.usedPercent = &percent
	}
	self.busy, self.total, self.readAt = busy, total, now
	return self.usedPercent
}

// orderDisks puts the disk that holds the home directory first and the rest by
// where they are mounted.
func orderDisks(disks []*ComputerDisk, home string) {
	homeMount := ""
	for _, disk := range disks {
		isAbove := disk.MountPath == "/" || home == disk.MountPath || strings.HasPrefix(home, disk.MountPath+"/")
		if isAbove && len(disk.MountPath) > len(homeMount) {
			homeMount = disk.MountPath
		}
	}
	sort.Slice(disks, func(left, right int) bool {
		if isLeftHome, isRightHome := disks[left].MountPath == homeMount, disks[right].MountPath == homeMount; isLeftHome != isRightHome {
			return isLeftHome
		}
		return disks[left].MountPath < disks[right].MountPath
	})
}
