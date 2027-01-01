package overload

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// procVariable names a directory read in place of /proc, for the tests: an overload is played with
// made-up files, never by overloading the computer.
const procVariable = "RELATEX_OVERLOAD_PROC"

func procRoot() string {
	if root := os.Getenv(procVariable); root != "" {
		return root
	}
	return "/proc"
}

// reading is one look at the machine.
type reading struct {
	load             float64 // the load average over the last minute
	cores            int
	available, total float64 // memory, in GB
}

func (r reading) loadLimit(limits Limits) float64 { return limits.LoadPerCore * float64(r.cores) }

func (r reading) freePercent() float64 { return 100 * r.available / r.total }

func (r reading) overLoad(limits Limits) bool {
	return limits.LoadPerCore > 0 && r.load > r.loadLimit(limits)
}

func (r reading) overMemory(limits Limits) bool {
	return limits.FreeMemoryPercent > 0 && r.freePercent() < limits.FreeMemoryPercent
}

func (r reading) over(limits Limits) bool { return r.overLoad(limits) || r.overMemory(limits) }

// read looks at the machine, which has this many processors (counted once: /proc/stat is slow to read);
// ok is false where its files are missing or hold something else.
func read(root string, cores int) (seen reading, ok bool) {
	average, err := os.ReadFile(filepath.Join(root, "loadavg"))
	if err != nil {
		return reading{}, false
	}
	first, _, _ := strings.Cut(string(average), " ")
	if seen.load, err = strconv.ParseFloat(first, 64); err != nil {
		return reading{}, false
	}
	memory, err := os.ReadFile(filepath.Join(root, "meminfo"))
	if err != nil {
		return reading{}, false
	}
	available, hasAvailable := gigabytes(string(memory), "MemAvailable:")
	total, hasTotal := gigabytes(string(memory), "MemTotal:")
	seen.available, seen.total, seen.cores = available, total, cores
	return seen, hasAvailable && hasTotal && total > 0 && cores > 0
}

const kilobytesPerGigabyte = 1024 * 1024

// gigabytes is the size a /proc file gives name; ok is false when it gives none.
func gigabytes(text, name string) (size float64, ok bool) {
	_, rest, _ := strings.Cut(text, name)
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0, false
	}
	kilobytes, err := strconv.ParseFloat(fields[0], 64)
	return kilobytes / kilobytesPerGigabyte, err == nil
}

// processors counts the computer's processors, not those this process may use (runtime.NumCPU): the
// load average is the whole computer's.
func processors(root string) int {
	text, err := os.ReadFile(filepath.Join(root, "stat"))
	if err != nil {
		return 0
	}
	count := 0
	for line := range strings.Lines(string(text)) {
		if strings.HasPrefix(line, "cpu") && !strings.HasPrefix(line, "cpu ") {
			count++
		}
	}
	return count
}

// holder is the memory all processes of one name hold together.
type holder struct {
	name      string
	processes int
	gigabytes float64
}

const holdersShown = 6

// memoryHolders are the names holding the most memory, largest first.
func memoryHolders(root string) []holder {
	byName := map[string]*holder{}
	paths, _ := filepath.Glob(filepath.Join(root, "[0-9]*", "status"))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue // the process has ended
		}
		text := string(data)
		name, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(text, "Name:")), "\n")
		if byName[name] == nil {
			byName[name] = &holder{name: name}
		}
		resident, _ := gigabytes(text, "VmRSS:") // a kernel thread has none
		byName[name].processes++
		byName[name].gigabytes += resident
	}
	found := make([]holder, 0, len(byName))
	for _, one := range byName {
		found = append(found, *one)
	}
	slices.SortFunc(found, func(a, b holder) int {
		if a.gigabytes != b.gigabytes {
			if a.gigabytes > b.gigabytes {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	return found[:min(holdersShown, len(found))]
}
