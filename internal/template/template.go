package template

import (
	"embed"
	"strings"
)

//go:embed drums/*.xml
var drumFS embed.FS

// Expected instrument id attributes and how many parts of each are required.
// Derived from Edge Cases Demo (marching band template).
var RequiredCounts = map[string]int{
	"piccolo":               1,
	"bb-clarinet":           2,
	"alto-saxophone":        2,
	"tenor-saxophone":       1,
	"bb-trumpet":            2,
	"mellophone":            1,
	"trombone":              2,
	"baritone-horn":         1,
	"tuba":                  1,
	"glockenspiel":          1,
	"marching-snare":        1,
	"marching-tenor-drums":  1,
	"marching-bass-drums":   1,
	"marching-cymbals":      1,
}

// KnownInstruments is the set of template instrument attributes.
var KnownInstruments = map[string]bool{
	"piccolo": true, "bb-clarinet": true, "alto-saxophone": true,
	"tenor-saxophone": true, "bb-trumpet": true, "mellophone": true,
	"trombone": true, "baritone-horn": true, "tuba": true, "sousaphone": true,
	"glockenspiel": true, "marching-snare": true, "marching-tenor-drums": true,
	"marching-bass-drums": true, "marching-cymbals": true,
}

// DrumlineKeys maps check/comply names to Instrument id attributes.
var DrumlineKeys = map[string]string{
	"snare":   "marching-snare",
	"tenor":   "marching-tenor-drums",
	"bass":    "marching-bass-drums",
	"cymbals": "marching-cymbals",
}

// RangeDefaults: professional (P) and amateur/comfort (A) concert MIDI ranges
// keyed by Instrument id attribute. Multi-part instruments use the wider
// first-part ranges from the demo when complying.
type Range struct {
	MinP, MaxP, MinA, MaxA int
}

var Ranges = map[string]Range{
	"piccolo":         {74, 108, 74, 105},
	"bb-clarinet":     {50, 93, 50, 89},
	"alto-saxophone":  {49, 80, 53, 77},
	"tenor-saxophone": {44, 74, 48, 70},
	"bb-trumpet":      {52, 85, 57, 82},
	"mellophone":      {48, 77, 50, 76},
	"trombone":        {41, 72, 43, 67},
	"baritone-horn":   {41, 70, 43, 67},
	"tuba":            {29, 55, 31, 53},
	"sousaphone":      {29, 55, 31, 53},
	"glockenspiel":    {81, 105, 81, 105},
}

// DrumXML returns the canonical drumset fragment for a marching instrument attr.
func DrumXML(instrumentAttr string) (string, bool) {
	var file string
	switch instrumentAttr {
	case "marching-snare":
		file = "drums/snare.xml"
	case "marching-tenor-drums":
		file = "drums/tenor.xml"
	case "marching-bass-drums":
		file = "drums/bass.xml"
	case "marching-cymbals":
		file = "drums/cymbals.xml"
	default:
		return "", false
	}
	b, err := drumFS.ReadFile(file)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// ShotPitches returns MIDI pitches whose drum name contains "Shot" (or Ping Shot).
func ShotPitches(drumXML string) map[int]bool {
	out := map[int]bool{}
	chunks := strings.Split(drumXML, "<Drum pitch=\"")
	for _, c := range chunks[1:] {
		end := strings.Index(c, "\"")
		if end < 0 {
			continue
		}
		var pitch int
		for _, ch := range c[:end] {
			if ch >= '0' && ch <= '9' {
				pitch = pitch*10 + int(ch-'0')
			}
		}
		nameStart := strings.Index(c, "<name>")
		nameEnd := strings.Index(c, "</name>")
		if nameStart >= 0 && nameEnd > nameStart {
			name := c[nameStart+6 : nameEnd]
			if strings.Contains(name, "Shot") || strings.Contains(name, "Ping") {
				out[pitch] = true
			}
		}
	}
	return out
}

// NormalizeInstrument maps sousaphone -> tuba for template counting.
func NormalizeInstrument(attr string) string {
	if attr == "sousaphone" {
		return "tuba"
	}
	return attr
}
