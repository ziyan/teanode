//go:build !linux

package computer

import (
	"runtime"
	"time"
)

// Other systems than Linux say how many cores they have, and nothing more yet:
// their figures are left out rather than shown as zero.

func (self *processorReading) health(string, time.Time) *ComputerHealth {
	return &ComputerHealth{CoreCount: runtime.NumCPU(), Disks: []*ComputerDisk{}}
}

func readProcessorTime() (busy, total uint64, isKnown bool) { return 0, 0, false }

type processTable struct{}

func readProcessTable() *processTable { return &processTable{} }

func (self *processTable) commandsUnder([]*herdrProcess) (int, *time.Time) { return 0, nil }
