package loadsim

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Report is <out>/report.json: one load run's numbers. The first block is the
// plan's contract (phase 1 of daemon-cpu-under-load); the rest says how the
// numbers were taken, so two runs can be compared honestly.
type Report struct {
	Sessions           int                `json:"sessions"`
	DurationS          float64            `json:"durationS"`
	DaemonCPUSec       float64            `json:"daemonCpuSec"`
	DaemonCPUPctOfCore float64            `json:"daemonCpuPctOfCore"`
	SpawnsPerMin       map[string]float64 `json:"spawnsPerMin"`
	SubsystemPct       map[string]float64 `json:"subsystemPct"`
	UnlabeledPct       float64            `json:"unlabeledPct"`
	SQLitePct          float64            `json:"sqlitePct"`
	GCPct              float64            `json:"gcPct"`
	LinesWritten       int64              `json:"linesWritten"`
	// IngestedLines is how many of LinesWritten the daemon had read (its
	// file_offsets) once the writers stopped and the pickup lag settled.
	IngestedLines int64 `json:"ingestedLines"`

	SpawnsTotalPerMin     float64     `json:"spawnsTotalPerMin"`
	Client                string      `json:"client,omitempty"`
	Clients               int         `json:"clients,omitempty"`
	Project               string      `json:"project,omitempty"`
	Fixture               string      `json:"fixture,omitempty"`
	LinesPerMinPerSession float64     `json:"linesPerMinPerSession"`
	MeanLineBytes         float64     `json:"meanLineBytes"`
	IdleTranscripts       int         `json:"idleTranscripts"`
	WarmupS               float64     `json:"warmupS"`
	ProfileSeconds        int         `json:"profileSeconds"`
	ProfileSamples        int         `json:"profileSamples"`
	ProfileCPUSec         float64     `json:"profileCpuSec"`
	DaemonLifetimeCPUSec  float64     `json:"daemonLifetimeCpuSec"`
	CPUTimeline           []CPUSample `json:"cpuTimeline,omitempty"`
	Polls                 int64       `json:"polls"`
	PollErrors            int64       `json:"pollErrors"`
	WSMessages            int64       `json:"wsMessages"`
	Leases                int64       `json:"leases"`
	LeaseErrors           int64       `json:"leaseErrors"`
	LinkPosts             int64       `json:"linkPosts"`
	LinkEvents            int64       `json:"linkEvents"`
	LinkPostErrors        int64       `json:"linkPostErrors"`
	LinkPolls             int64       `json:"linkPolls"`
	LinkPollErrors        int64       `json:"linkPollErrors"`
	ClaudeStubCalls       int         `json:"claudeStubCalls"`
	DBFrom                string      `json:"dbFrom,omitempty"`
	DBBytes               int64       `json:"dbBytes"`
	StartedAt             string      `json:"startedAt"`
	Notes                 []string    `json:"notes,omitempty"`
}

// CPUSample is the daemon's cumulative CPU at one moment of the run.
type CPUSample struct {
	AtS       float64 `json:"atS"`       // seconds since the measured window opened (negative: warm-up)
	CPUSec    float64 `json:"cpuSec"`    // cumulative user+sys seconds (ps -o time)
	PctOfCore float64 `json:"pctOfCore"` // rate since the previous sample
	// Load1 is the host's 1-minute load average at the sample: a contended
	// host (a sync storm, a parallel build) inflates the daemon's CPU per unit
	// of work and stretches the run's own timing, so a reader can discount it.
	Load1 float64 `json:"load1"`
}

// WriteFile writes r as indented JSON.
func (r Report) WriteFile(path string) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// CPUPctOfCore is cpuSec spent over wall, as a percentage of one core (200 =
// two cores busy). 0 without wall time.
func CPUPctOfCore(cpuSec float64, wall time.Duration) float64 {
	if wall <= 0 {
		return 0
	}
	return round2(cpuSec / wall.Seconds() * 100)
}

// SpawnRates is spawns per minute per site between two counter snapshots;
// sites that did not move are left out.
func SpawnRates(before, after map[string]int64, wall time.Duration) map[string]float64 {
	out := map[string]float64{}
	if wall <= 0 {
		return out
	}
	for site, n := range after {
		if d := n - before[site]; d > 0 {
			out[site] = round2(float64(d) / wall.Minutes())
		}
	}
	return out
}

// ParsePSTime parses ps's cumulative CPU time, "[[dd-]hh:]mm:ss[.cc]", into seconds.
func ParsePSTime(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("loadsim: empty ps time")
	}
	days := 0.0
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil || d == "" {
			return 0, fmt.Errorf("loadsim: ps time %q: bad days", s)
		}
		days, s = float64(n), rest
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("loadsim: ps time %q: want [hh:]mm:ss", s)
	}
	secs, err := strconv.ParseFloat(parts[len(parts)-1], 64)
	if err != nil || secs < 0 {
		return 0, fmt.Errorf("loadsim: ps time %q: bad seconds", s)
	}
	total := secs + days*86400
	mult := 60.0
	for i := len(parts) - 2; i >= 0; i-- {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return 0, fmt.Errorf("loadsim: ps time %q: bad field %q", s, parts[i])
		}
		total += float64(n) * mult
		mult *= 60
	}
	return total, nil
}

// Shares is a CPU profile split the way the report needs it: per subsystem
// label, unlabelled, and the samples whose stack is in SQLite or the GC.
type Shares struct {
	TotalNanos   int64
	Samples      int // distinct stacks (sample records)
	SubsystemPct map[string]float64
	UnlabeledPct float64
	SQLitePct    float64 // a frame in modernc.org/sqlite
	GCPct        float64 // a frame in runtime.gc* or runtime.mallocgc*
	// SubsystemSQLitePct is, per subsystem, the share of ALL samples that are
	// both that subsystem's and in SQLite — who drives the database.
	SubsystemSQLitePct map[string]float64
}

// LabelKey is the pprof label the daemon records subsystems under
// (internal/proflabel.Key; repeated here so the report reader needs no daemon
// package).
const LabelKey = "subsystem"

// ProfileShares reads a (gzipped or raw) pprof CPU profile and splits it.
// Weights are the "cpu" sample value when the profile has one, else the first.
func ProfileShares(r io.Reader) (Shares, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return Shares{}, err
	}
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return Shares{}, fmt.Errorf("loadsim: profile: %w", err)
		}
		if raw, err = io.ReadAll(zr); err != nil {
			return Shares{}, fmt.Errorf("loadsim: profile: %w", err)
		}
	}
	p, err := decodeProfile(raw)
	if err != nil {
		return Shares{}, err
	}
	return p.shares()
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func pct(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

// ---- a minimal decoder for the pprof protobuf (profile.proto) ----

type pbSample struct {
	locs   []uint64
	values []int64
	labels [][2]int64 // key, str (string-table indexes)
}

type profile struct {
	sampleTypes []int64 // type string index per value
	samples     []pbSample
	locFuncs    map[uint64][]uint64 // location id → function ids (inlined first)
	funcNames   map[uint64]int64    // function id → name string index
	strs        []string
}

var errProfile = errors.New("loadsim: not a pprof profile")

type pbField struct {
	num  int
	wire int
	v    uint64
	b    []byte
}

// pbFields walks one message's fields.
func pbFields(b []byte, fn func(f pbField) error) error {
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return errProfile
		}
		b = b[n:]
		f := pbField{num: int(key >> 3), wire: int(key & 7)}
		switch f.wire {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return errProfile
			}
			f.v, b = v, b[n:]
		case 1:
			if len(b) < 8 {
				return errProfile
			}
			f.v, b = binary.LittleEndian.Uint64(b), b[8:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return errProfile
			}
			f.b, b = b[n:n+int(l)], b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return errProfile
			}
			f.v, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		default:
			return errProfile
		}
		if f.num <= 0 {
			return errProfile
		}
		if err := fn(f); err != nil {
			return err
		}
	}
	return nil
}

// pbUints is a repeated varint field, packed (wire 2) or not (wire 0).
func pbUints(f pbField, out []uint64) ([]uint64, error) {
	if f.wire == 0 {
		return append(out, f.v), nil
	}
	if f.wire != 2 {
		return out, errProfile
	}
	b := f.b
	for len(b) > 0 {
		v, n := binary.Uvarint(b)
		if n <= 0 {
			return out, errProfile
		}
		out, b = append(out, v), b[n:]
	}
	return out, nil
}

func decodeProfile(b []byte) (*profile, error) {
	p := &profile{locFuncs: map[uint64][]uint64{}, funcNames: map[uint64]int64{}}
	err := pbFields(b, func(f pbField) error {
		switch f.num {
		case 1: // sample_type
			if f.wire != 2 {
				return errProfile
			}
			var typ int64
			if err := pbFields(f.b, func(g pbField) error {
				if g.num == 1 {
					typ = int64(g.v)
				}
				return nil
			}); err != nil {
				return err
			}
			p.sampleTypes = append(p.sampleTypes, typ)
		case 2: // sample
			if f.wire != 2 {
				return errProfile
			}
			var s pbSample
			if err := pbFields(f.b, func(g pbField) error {
				var err error
				switch g.num {
				case 1:
					s.locs, err = pbUints(g, s.locs)
				case 2:
					var vs []uint64
					vs, err = pbUints(g, nil)
					for _, v := range vs {
						s.values = append(s.values, int64(v))
					}
				case 3:
					if g.wire != 2 {
						return errProfile
					}
					var l [2]int64
					err = pbFields(g.b, func(h pbField) error {
						switch h.num {
						case 1:
							l[0] = int64(h.v)
						case 2:
							l[1] = int64(h.v)
						}
						return nil
					})
					s.labels = append(s.labels, l)
				}
				return err
			}); err != nil {
				return err
			}
			p.samples = append(p.samples, s)
		case 4: // location
			if f.wire != 2 {
				return errProfile
			}
			var id uint64
			var funcs []uint64
			if err := pbFields(f.b, func(g pbField) error {
				switch g.num {
				case 1:
					id = g.v
				case 4: // line
					if g.wire != 2 {
						return errProfile
					}
					return pbFields(g.b, func(h pbField) error {
						if h.num == 1 {
							funcs = append(funcs, h.v)
						}
						return nil
					})
				}
				return nil
			}); err != nil {
				return err
			}
			p.locFuncs[id] = funcs
		case 5: // function
			if f.wire != 2 {
				return errProfile
			}
			var id uint64
			var name int64
			if err := pbFields(f.b, func(g pbField) error {
				switch g.num {
				case 1:
					id = g.v
				case 2:
					name = int64(g.v)
				}
				return nil
			}); err != nil {
				return err
			}
			p.funcNames[id] = name
		case 6: // string_table
			if f.wire != 2 {
				return errProfile
			}
			p.strs = append(p.strs, string(f.b))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(p.strs) == 0 || p.strs[0] != "" || len(p.sampleTypes) == 0 {
		return nil, errProfile
	}
	return p, nil
}

func (p *profile) str(i int64) string {
	if i < 0 || int(i) >= len(p.strs) {
		return ""
	}
	return p.strs[i]
}

func (p *profile) shares() (Shares, error) {
	vi := 0
	for i, t := range p.sampleTypes {
		if p.str(t) == "cpu" {
			vi = i
		}
	}
	// Per location: does it contain a SQLite / GC frame?
	type cls struct{ sqlite, gc bool }
	memo := map[uint64]cls{}
	classify := func(loc uint64) cls {
		if c, ok := memo[loc]; ok {
			return c
		}
		var c cls
		for _, fid := range p.locFuncs[loc] {
			name := p.str(p.funcNames[fid])
			if strings.Contains(name, "modernc.org/sqlite") {
				c.sqlite = true
			}
			if strings.HasPrefix(name, "runtime.gc") || strings.HasPrefix(name, "runtime.mallocgc") {
				c.gc = true
			}
		}
		memo[loc] = c
		return c
	}
	var total, unlabeled, sqlite, gc int64
	bySub := map[string]int64{}
	subSQL := map[string]int64{}
	for _, s := range p.samples {
		if vi >= len(s.values) {
			continue
		}
		v := s.values[vi]
		total += v
		sub := ""
		for _, l := range s.labels {
			if p.str(l[0]) == LabelKey {
				sub = p.str(l[1])
			}
		}
		var inSQL, inGC bool
		for _, loc := range s.locs {
			c := classify(loc)
			inSQL = inSQL || c.sqlite
			inGC = inGC || c.gc
		}
		if sub == "" {
			unlabeled += v
		} else {
			bySub[sub] += v
		}
		if inSQL {
			sqlite += v
			if sub != "" {
				subSQL[sub] += v
			}
		}
		if inGC {
			gc += v
		}
	}
	sh := Shares{
		TotalNanos:         total,
		Samples:            len(p.samples),
		SubsystemPct:       map[string]float64{},
		SubsystemSQLitePct: map[string]float64{},
		UnlabeledPct:       pct(unlabeled, total),
		SQLitePct:          pct(sqlite, total),
		GCPct:              pct(gc, total),
	}
	for k, v := range bySub {
		sh.SubsystemPct[k] = pct(v, total)
	}
	for k, v := range subSQL {
		sh.SubsystemSQLitePct[k] = pct(v, total)
	}
	return sh, nil
}
