// Package hoststat samples the host's CPU, memory, swap and disk headroom
// and Swarmery's own share of it, CGO-free like internal/procbudget: darwin
// reads `sysctl` and `vm_stat`, linux reads /proc/loadavg and /proc/meminfo.
// Every reader is injected, so tests run the real parsers against fixtures
// in testdata/ rather than the live machine.
package hoststat

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ParseLoadavgDarwin parses `sysctl -n vm.loadavg` output: "{ 6.36 5.40 5.38 }".
func ParseLoadavgDarwin(out []byte) (l1, l5, l15 float64, err error) {
	s := strings.TrimSpace(string(out))
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	f := strings.Fields(s)
	if len(f) != 3 {
		return 0, 0, 0, fmt.Errorf("hoststat: vm.loadavg %q: want 3 fields", string(out))
	}
	return parseFloat3(f)
}

// ParseLoadavgLinux parses /proc/loadavg: "0.52 0.58 0.59 2/543 12345".
func ParseLoadavgLinux(out []byte) (l1, l5, l15 float64, err error) {
	f := strings.Fields(string(out))
	if len(f) < 3 {
		return 0, 0, 0, fmt.Errorf("hoststat: /proc/loadavg %q: want >= 3 fields", string(out))
	}
	return parseFloat3(f[:3])
}

func parseFloat3(f []string) (a, b, c float64, err error) {
	vals := make([]float64, 3)
	for i, s := range f {
		vals[i], err = strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("hoststat: loadavg field %q: %w", s, err)
		}
	}
	return vals[0], vals[1], vals[2], nil
}

// ParseMemsizeDarwin parses `sysctl -n hw.memsize` (bytes) into whole MB.
func ParseMemsizeDarwin(out []byte) (totalMB int, err error) {
	s := strings.TrimSpace(string(out))
	b, err := strconv.ParseInt(s, 10, 64)
	if err != nil || b <= 0 {
		return 0, fmt.Errorf("hoststat: hw.memsize %q: unparsable", s)
	}
	return int(b >> 20), nil
}

// ParseSwapusageDarwin parses `sysctl vm.swapusage`:
// "total = 1024.00M  used = 256.50M  free = 767.50M  (encrypted)".
func ParseSwapusageDarwin(out []byte) (usedMB, totalMB int, err error) {
	total, ok1 := swapField(string(out), "total")
	used, ok2 := swapField(string(out), "used")
	if !ok1 || !ok2 {
		return 0, 0, fmt.Errorf("hoststat: vm.swapusage %q: missing total/used", string(out))
	}
	return int(used), int(total), nil
}

// swapField reads "<name> = <N>.<NN>M" out of vm.swapusage's one-line output.
func swapField(s, name string) (mb float64, ok bool) {
	idx := strings.Index(s, name+" =")
	if idx < 0 {
		return 0, false
	}
	rest := strings.TrimSpace(s[idx+len(name)+2:])
	end := strings.IndexAny(rest, "M")
	if end < 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(rest[:end]), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// darwinVMStat is what ParseVMStatDarwin reads off `vm_stat`'s header and
// page-count rows.
type darwinVMStat struct {
	PageSize                            int64
	Free, Inactive, Speculative, Active int64
}

// ParseVMStatDarwin parses `vm_stat`'s page size and the page counts the
// available-memory formula needs (free + inactive + speculative).
func ParseVMStatDarwin(out []byte) (darwinVMStat, error) {
	var v darwinVMStat
	sc := newScanner(out)
	pageSizeFound := false
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.Contains(line, "page size of"):
			if n, ok := extractInt(line, "page size of", "bytes"); ok {
				v.PageSize, pageSizeFound = n, true
			}
		case strings.HasPrefix(line, "Pages free:"):
			v.Free, _ = pageCount(line)
		case strings.HasPrefix(line, "Pages inactive:"):
			v.Inactive, _ = pageCount(line)
		case strings.HasPrefix(line, "Pages speculative:"):
			v.Speculative, _ = pageCount(line)
		case strings.HasPrefix(line, "Pages active:"):
			v.Active, _ = pageCount(line)
		}
	}
	if !pageSizeFound {
		return darwinVMStat{}, errors.New("hoststat: vm_stat: no page size line")
	}
	return v, nil
}

// pageCount reads the trailing "<digits>." off a vm_stat row.
func pageCount(line string) (int64, bool) {
	_, rest, ok := strings.Cut(line, ":")
	if !ok {
		return 0, false
	}
	rest = strings.TrimSpace(rest)
	rest = strings.TrimSuffix(rest, ".")
	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// extractInt reads the integer between "page size of" and "bytes" in
// vm_stat's header line.
func extractInt(line, after, before string) (int64, bool) {
	i := strings.Index(line, after)
	if i < 0 {
		return 0, false
	}
	rest := line[i+len(after):]
	j := strings.Index(rest, before)
	if j < 0 {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(rest[:j]), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// linuxMeminfo is what ParseMeminfoLinux reads off /proc/meminfo.
type linuxMeminfo struct {
	TotalMB, AvailMB, SwapTotalMB, SwapFreeMB int
}

// ParseMeminfoLinux parses /proc/meminfo's MemTotal, MemAvailable, SwapTotal
// and SwapFree lines (kB → whole MB).
func ParseMeminfoLinux(out []byte) (linuxMeminfo, error) {
	var m linuxMeminfo
	have := map[string]bool{}
	sc := newScanner(out)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		kb, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			continue
		}
		mb := int(kb >> 10)
		switch f[0] {
		case "MemTotal:":
			m.TotalMB, have["total"] = mb, true
		case "MemAvailable:":
			m.AvailMB, have["avail"] = mb, true
		case "SwapTotal:":
			m.SwapTotalMB, have["swaptotal"] = mb, true
		case "SwapFree:":
			m.SwapFreeMB, have["swapfree"] = mb, true
		}
	}
	if !have["total"] || !have["avail"] {
		return linuxMeminfo{}, fmt.Errorf("hoststat: /proc/meminfo: missing MemTotal/MemAvailable")
	}
	return m, nil
}

func newScanner(b []byte) *lineScanner { return &lineScanner{data: b} }

// lineScanner is a tiny newline splitter — avoids pulling bufio.Scanner's
// line-length limit into callers that never see an oversized line here.
type lineScanner struct {
	data []byte
	line string
}

func (s *lineScanner) Scan() bool {
	if len(s.data) == 0 {
		return false
	}
	i := bytes.IndexByte(s.data, '\n')
	if i < 0 {
		s.line, s.data = string(s.data), nil
		return true
	}
	s.line, s.data = string(s.data[:i]), s.data[i+1:]
	return true
}

func (s *lineScanner) Text() string { return s.line }
