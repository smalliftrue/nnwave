package score

import "strings"

// Severity levels for notation warnings.
type Severity int

const (
	Minor Severity = iota
	Reg
	Major
)

func (s Severity) String() string {
	switch s {
	case Minor:
		return "MINOR"
	case Reg:
		return "WARN"
	case Major:
		return "MAJOR"
	default:
		return "?"
	}
}

func ParseSeverityFlag(name string) (Severity, bool) {
	switch name {
	case "minor":
		return Minor, true
	case "reg":
		return Reg, true
	case "major":
		return Major, true
	default:
		return Reg, false
	}
}

// Warning is one check finding.
type Warning struct {
	Staff      string
	PartName   string
	Measure    int // 1-based
	Severity   Severity
	Code       string
	Message    string
}

// Score is a parsed MSCX document with enough structure for checks and rewrites.
type Score struct {
	Raw      []byte
	Division int
	Parts    []Part
	Staffs   []StaffMusic // musical content keyed by staff id order
}

type Part struct {
	ID                 string
	StaffIDs           []string // usually one
	TrackName          string
	LongName           string
	ShortName          string
	InstrumentAttr     string // Instrument id="..."
	InstrumentID       string // <instrumentId>
	MinPitchP, MaxPitchP int
	MinPitchA, MaxPitchA int
	HasPitchRange      bool
	TransposeChromatic int
	TransposeDiatonic  int
	UseDrumset         bool
	Drums              []DrumDef
	Clef               string // inferred
	IsPercussion       bool
	IsWindBrass        bool
}

type DrumDef struct {
	Pitch int
	Head  string
	Name  string
	Line  int
	Voice int
	XML   string // original element text for comply
}

type StaffMusic struct {
	ID       string
	PartIdx  int
	Measures []Measure
}

type Measure struct {
	Index          int // 0-based within staff
	SigN           int
	SigD           int
	Key            int    // concertKey fifths; 0 if none seen yet
	LenAttr        string // raw Measure len="N/D" if present (pickup / irregular length)
	Pickup         bool   // true if measure is a pickup / irregular short bar
	StaffTextTicks []int  // ticks where StaffText appears in the primary voice
	Events         []Event
}

// SupportedMeter is 4/4, cut time (2/2), or 12/8.
func SupportedMeter(sigN, sigD int) bool {
	return (sigN == 4 && sigD == 4) ||
		(sigN == 2 && sigD == 2) ||
		(sigN == 12 && sigD == 8)
}

// WindExposeTick returns the tick within a full bar where wind/brass should
// expose a new attack (beat 3 in 4/4; midpoint in cut time; six eighths in 12/8).
// ok is false for unsupported meters.
func WindExposeTick(division, sigN, sigD int) (tick int, ok bool) {
	switch {
	case sigN == 4 && sigD == 4:
		// Beat 3 = two quarter notes.
		return division * 2, true
	case sigN == 2 && sigD == 2:
		// Cut time: expose at midpoint (one half note = two quarters).
		return division * 2, true
	case sigN == 12 && sigD == 8:
		// Six eighth notes after the barline.
		eighth := division / 2
		return eighth * 6, true
	default:
		return 0, false
	}
}

// BeatUnitTicks is the meter’s beat size in score ticks (quarter in 4/4, half
// in cut time, dotted quarter in 12/8).
func BeatUnitTicks(division, sigN, sigD int) (int, bool) {
	switch {
	case sigN == 4 && sigD == 4:
		return division, true
	case sigN == 2 && sigD == 2:
		return division * 2, true
	case sigN == 12 && sigD == 8:
		return (division / 2) * 3, true
	default:
		return 0, false
	}
}

// OnBeatSpan reports whether an event both begins and ends on a beat proper.
func OnBeatSpan(tick, durationTicks, division, sigN, sigD int) bool {
	beat, ok := BeatUnitTicks(division, sigN, sigD)
	if !ok || beat <= 0 {
		return false
	}
	end := tick + durationTicks
	return tick%beat == 0 && end%beat == 0
}

// SkipWindThirdBeat reports whether a note/rest should be ignored by third-beat
// exposure/check:
//   - longer than a written half in 4/4 or cut time, or longer than a dotted
//     half in 12/8; or
//   - both begins and ends on a beat proper (on-beat).
func SkipWindThirdBeat(tick, durationTicks, division, sigN, sigD int) bool {
	switch {
	case sigN == 4 && sigD == 4:
		if durationTicks > division*2 { // > half
			return true
		}
	case sigN == 2 && sigD == 2:
		if durationTicks > division*2 { // > written half
			return true
		}
	case sigN == 12 && sigD == 8:
		if durationTicks > division*3 { // > dotted half
			return true
		}
	default:
		return false
	}
	return OnBeatSpan(tick, durationTicks, division, sigN, sigD)
}

// SkipPercBeatExpose reports whether a perc note/rest should be left alone for
// beat exposure: both begins and ends on a beat proper.
func SkipPercBeatExpose(tick, durationTicks, division, sigN, sigD int) bool {
	return OnBeatSpan(tick, durationTicks, division, sigN, sigD)
}

// PercBeatTicks returns beat boundary ticks (excluding 0) for percussion expose.
func PercBeatTicks(division, sigN, sigD, mlen int) ([]int, bool) {
	var beat int
	switch {
	case sigN == 4 && sigD == 4:
		beat = division // quarter
	case sigN == 2 && sigD == 2:
		beat = division * 2 // half
	case sigN == 12 && sigD == 8:
		beat = (division / 2) * 3 // dotted quarter
	default:
		return nil, false
	}
	var out []int
	for t := beat; t < mlen; t += beat {
		out = append(out, t)
	}
	return out, true
}

// Event is a Chord or Rest in a voice (voice 0 only for v1).
type Event struct {
	Kind          string // "chord" or "rest"
	Tick          int    // offset within measure, in divisions
	DurationTicks int
	DurationType  string
	Dots          int
	Notes         []Note
	Articulations []string
	StemDir       string
	// Decorated is true when the chord is not a plain note — articulations,
	// tremolo/buzz roll, ornaments, ties, lyrics, staff text at this tick, etc.
	// Plain long percussion notes may be shortened; decorated ones are left alone.
	Decorated bool
	RawStart  int // byte offset in Raw of '<' of element; -1 if unknown
	RawEnd    int
}

// ChordXMLDecorated reports whether chord XML contains anything beyond a plain note.
func ChordXMLDecorated(chordXML string) bool {
	markers := []string{
		"<Tremolo", "<Articulation", "<Ornament", "<Fermata",
		"<Arpeggio", "<Trill", "<Vibrato", "<Wiggle", "<Lyrics",
		"<Symbol", "<Fingering", "<FiguredBass", "<Harmony",
		`<Spanner type="`, // ties, slurs, etc.
	}
	for _, m := range markers {
		if strings.Contains(chordXML, m) {
			return true
		}
	}
	return false
}

type Note struct {
	Pitch      int
	TPC        int
	TPC2       int // 0 if absent
	HasTPC2    bool
	Head       string
	TieStart   bool
	TieEnd     bool
	Accidental string // subtype if present
}

// DurationTicks returns length in score ticks for a named duration.
func DurationTicks(division int, durationType string, dots int, measureLen int) int {
	var base int
	switch durationType {
	case "measure":
		return measureLen
	case "longa":
		base = division * 16
	case "breve":
		base = division * 8
	case "whole":
		base = division * 4
	case "half":
		base = division * 2
	case "quarter":
		base = division
	case "eighth":
		base = division / 2
	case "16th":
		base = division / 4
	case "32nd":
		base = division / 8
	case "64th":
		base = division / 16
	case "128th":
		base = division / 32
	default:
		base = division
	}
	ticks := base
	extra := base
	for i := 0; i < dots; i++ {
		extra /= 2
		ticks += extra
	}
	return ticks
}

// MeasureLength in ticks from time signature.
func MeasureLength(division, sigN, sigD int) int {
	if sigN == 0 {
		sigN = 4
	}
	if sigD == 0 {
		sigD = 4
	}
	// whole-note ticks = division*4; beat = that / sigD; measure = beat * sigN
	return division * 4 * sigN / sigD
}

// TypeDotsForTicks chooses a simple durationType+dots covering exactly ticks, if possible.
func TypeDotsForTicks(division, ticks int) (string, int, bool) {
	candidates := []struct {
		name string
		base int
	}{
		{"whole", division * 4},
		{"half", division * 2},
		{"quarter", division},
		{"eighth", division / 2},
		{"16th", division / 4},
		{"32nd", division / 8},
	}
	for _, c := range candidates {
		if c.base == ticks {
			return c.name, 0, true
		}
		if c.base+c.base/2 == ticks {
			return c.name, 1, true
		}
		if c.base+c.base/2+c.base/4 == ticks {
			return c.name, 2, true
		}
	}
	return "", 0, false
}
