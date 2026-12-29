//go:build linux

package computer

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// diskSmallest leaves out boot partitions and the like, which say nothing
// about how much room there is to work.
const diskSmallest = 8 << 30

// diskFileSystems are the kinds a disk is formatted with; the rest of
// /proc/mounts is the kernel's own, containers' layers and network shares.
var diskFileSystems = map[string]bool{"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "f2fs": true, "zfs": true, "bcachefs": true}

func (self *processorReading) health(home string, now time.Time) *ComputerHealth {
	health := &ComputerHealth{CoreCount: runtime.NumCPU(), CPUUsedPercent: self.used(now), Disks: []*ComputerDisk{}}
	if content, err := os.ReadFile("/proc/loadavg"); err == nil {
		if fields := strings.Fields(string(content)); len(fields) > 0 {
			if load, err := strconv.ParseFloat(fields[0], 64); err == nil {
				health.LoadAverage = &load
			}
		}
	}
	if content, err := os.ReadFile("/proc/meminfo"); err == nil {
		figures := map[string]int64{}
		for _, line := range strings.Split(string(content), "\n") {
			name, rest, _ := strings.Cut(line, ":")
			if fields := strings.Fields(rest); len(fields) > 0 {
				kilobytes, _ := strconv.ParseInt(fields[0], 10, 64)
				figures[name] = kilobytes << 10
			}
		}
		if total := figures["MemTotal"]; total > 0 {
			used := total - figures["MemAvailable"]
			health.MemoryTotalBytes, health.MemoryUsedBytes = &total, &used
		}
	}
	health.TemperatureCelsius = readTemperature("/sys")
	if content, err := os.ReadFile("/proc/self/mounts"); err == nil {
		isSeen := map[string]bool{}
		for _, line := range strings.Split(string(content), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 || !diskFileSystems[fields[2]] || isSeen[fields[0]] {
				continue
			}
			mountPath := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`).Replace(fields[1])
			var status syscall.Statfs_t
			if err := syscall.Statfs(mountPath, &status); err != nil {
				continue
			}
			isSeen[fields[0]] = true
			// What a program may still write, and the size that leaves out
			// what is kept for the administrator, as df reckons it.
			blockBytes := int64(status.Bsize)
			free := int64(status.Bavail) * blockBytes
			total := int64(status.Blocks-status.Bfree)*blockBytes + free
			if total < diskSmallest {
				continue
			}
			health.Disks = append(health.Disks, &ComputerDisk{MountPath: mountPath, FreeBytes: free, TotalBytes: total})
		}
	}
	orderDisks(health.Disks, home)
	return health
}

// readProcessorTime is the processor's busy and whole time since it started.
func readProcessorTime() (busy, total uint64, isKnown bool) {
	content, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	line, _, _ := bytes.Cut(content, []byte("\n"))
	fields := strings.Fields(string(line))
	if len(fields) < 6 || fields[0] != "cpu" {
		return 0, 0, false
	}
	// The guest times at the end are in the user times already.
	for index, field := range fields[1:min(len(fields), 9)] {
		ticks, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		total += ticks
		if index != 3 && index != 4 {
			busy += ticks
		}
	}
	return busy, total, true
}

// readTemperature is the processor's temperature from its own sensor, or nil.
func readTemperature(root string) *float64 {
	names, _ := filepath.Glob(filepath.Join(root, "class", "hwmon", "*", "name"))
	for _, namePath := range names {
		name, err := os.ReadFile(namePath)
		if err != nil {
			continue
		}
		switch strings.TrimSpace(string(name)) {
		case "coretemp", "k10temp", "zenpower", "cpu_thermal":
			if celsius := readMillidegrees(filepath.Join(filepath.Dir(namePath), "temp1_input")); celsius != nil {
				return celsius
			}
		}
	}
	types, _ := filepath.Glob(filepath.Join(root, "class", "thermal", "thermal_zone*", "type"))
	for _, typePath := range types {
		kind, err := os.ReadFile(typePath)
		if err == nil && (strings.TrimSpace(string(kind)) == "x86_pkg_temp" || strings.HasPrefix(string(kind), "cpu")) {
			if celsius := readMillidegrees(filepath.Join(filepath.Dir(typePath), "temp")); celsius != nil {
				return celsius
			}
		}
	}
	return nil
}

func readMillidegrees(path string) *float64 {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	millidegrees, err := strconv.ParseFloat(strings.TrimSpace(string(content)), 64)
	if err != nil || millidegrees <= 0 {
		return nil
	}
	celsius := millidegrees / 1000
	return &celsius
}

// processTable is every process by its parent, read once for all panes.
type processTable struct {
	childrenOf map[int][]int
	nameOf     map[int]string
}

func readProcessTable() *processTable {
	table := &processTable{childrenOf: map[int][]int{}, nameOf: map[int]string{}}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return table
	}
	for _, entry := range entries {
		processId, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		nameStart, nameEnd := bytes.IndexByte(stat, '('), bytes.LastIndexByte(stat, ')')
		if nameStart < 0 || nameEnd < nameStart {
			continue
		}
		fields := strings.Fields(string(stat[nameEnd+1:]))
		if len(fields) < 2 {
			continue
		}
		parentId, _ := strconv.Atoi(fields[1])
		table.childrenOf[parentId] = append(table.childrenOf[parentId], processId)
		table.nameOf[processId] = string(stat[nameStart+1 : nameEnd])
	}
	return table
}

// commandShells are what the coding agents start a command in.
var commandShells = map[string]bool{"bash": true, "sh": true, "zsh": true, "dash": true, "fish": true}

// commandsUnder counts the commands the coding agent in a pane runs now, and
// says when the oldest started: the shells right under the agent's process.
func (self *processTable) commandsUnder(paneProcesses []*herdrProcess) (int, *time.Time) {
	count := 0
	var oldestAt *time.Time
	for _, process := range paneProcesses {
		if commandShells[process.Name] {
			continue
		}
		for _, parentId := range append([]int{process.ProcessID}, self.wrapped(process.ProcessID)...) {
			for _, childId := range self.childrenOf[parentId] {
				if !commandShells[self.nameOf[childId]] {
					continue
				}
				count++
				if startedAt, err := startTimeOfProcess(childId); err == nil && (oldestAt == nil || startedAt.Before(*oldestAt)) {
					oldestAt = &startedAt
				}
			}
		}
	}
	return count, oldestAt
}

// wrapped is the coding agent's own process when a launcher runs it: Codex is
// a small program that starts the real one.
func (self *processTable) wrapped(processId int) []int {
	var found []int
	for _, childId := range self.childrenOf[processId] {
		if name := self.nameOf[childId]; name == "codex" || name == "claude" {
			found = append(found, childId)
		}
	}
	return found
}
