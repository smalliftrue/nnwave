// Package pitch implements MuseScore tonal pitch class (TPC) helpers.
//
// MSCX stores sounding MIDI in <pitch> and spelling in <tpc> (concert) /
// <tpc2> (written, when transposed). Accidentals are usually derived from TPC
// relative to the key, but may also appear explicitly as <Accidental><subtype>.
package pitch

import "strings"

// MuseScore TPC layout (natural row centered at 14–19):
//
//	Fbb Cbb Gbb Dbb Abb Ebb Bbb
//	Fb  Cb  Gb  Db  Ab  Eb  Bb
//	F   C   G   D   A   E   B
//	F#  C#  G#  D#  A#  E#  B#
//	F## C## G## D## A## E## B##
const (
	TPCMin = -1
	TPCMax = 33
)

var stepNames = []string{"C", "D", "E", "F", "G", "A", "B"}

// TPCAlteration returns the accidental alteration encoded by tpc (-2..+2).
func TPCAlteration(tpc int) int {
	return (tpc + 1) / 7
}

// TPCStep returns diatonic step 0=C .. 6=B.
func TPCStep(tpc int) int {
	// MuseScore: circle-of-fifths order F C G D A E B via (tpc+1)%7.
	steps := []int{3, 0, 4, 1, 5, 2, 6}
	mod := (tpc + 1) % 7
	if mod < 0 {
		mod += 7
	}
	return steps[mod]
}

// PitchClass returns 0–11 chromatic class from MIDI pitch.
func PitchClass(midi int) int {
	pc := midi % 12
	if pc < 0 {
		pc += 12
	}
	return pc
}

// NameFromTPC returns a spelling like "C#", "Db", "Ebb".
func NameFromTPC(tpc int) string {
	if tpc < TPCMin || tpc > TPCMax {
		return "?"
	}
	step := TPCStep(tpc)
	alt := TPCAlteration(tpc) - 2 // MuseScore stores alteration+2 in the /7 quotient region
	// More reliable: natural TPCs are 13–19 for F–B; alteration = (tpc - naturalBase) / 7
	naturals := map[int]int{0: 14, 1: 16, 2: 18, 3: 13, 4: 15, 5: 17, 6: 19}
	base := naturals[step]
	alt = (tpc - base) / 7
	name := stepNames[step]
	switch alt {
	case -2:
		return name + "bb"
	case -1:
		return name + "b"
	case 0:
		return name
	case 1:
		return name + "#"
	case 2:
		return name + "##"
	default:
		return name
	}
}

// TPCFromStepAlt builds a TPC from diatonic step (0=C) and alteration (-2..2).
func TPCFromStepAlt(step, alt int) int {
	naturals := []int{14, 16, 18, 13, 15, 17, 19}
	return naturals[step] + 7*alt
}

// EnharmonicTPCs returns all TPCs that sound like the given MIDI pitch class.
func EnharmonicTPCs(midi int) []int {
	pc := PitchClass(midi)
	var out []int
	for tpc := TPCMin; tpc <= TPCMax; tpc++ {
		if midiPCFromTPC(tpc) == pc {
			out = append(out, tpc)
		}
	}
	return out
}

func midiPCFromTPC(tpc int) int {
	// C natural = 14 -> pc 0; each step +2 or -5 etc.
	// MuseScore: pitch = (tpc - 14) * ... use step+alt
	step := TPCStep(tpc)
	naturals := []int{14, 16, 18, 13, 15, 17, 19}
	alt := (tpc - naturals[step]) / 7
	semis := []int{0, 2, 4, 5, 7, 9, 11}
	pc := semis[step] + alt
	pc %= 12
	if pc < 0 {
		pc += 12
	}
	return pc
}

// PreferFlat reports whether a flat-leaning key signature prefers flats.
// concertKey / actualKey use MuseScore circle-of-fifths: negative = flats.
func PreferFlat(keyFifths int) bool {
	return keyFifths < 0
}

// IsDoubleAccidental is true for double sharp/flat TPCs.
func IsDoubleAccidental(tpc int) bool {
	alt := alterationOf(tpc)
	return alt == 2 || alt == -2
}

// IsCFFlat is Cb or Fb.
func IsCFFlat(tpc int) bool {
	n := NameFromTPC(tpc)
	return n == "Cb" || n == "Fb"
}

// IsBESharp is B# or E#.
func IsBESharp(tpc int) bool {
	n := NameFromTPC(tpc)
	return n == "B#" || n == "E#"
}

func alterationOf(tpc int) int {
	step := TPCStep(tpc)
	naturals := []int{14, 16, 18, 13, 15, 17, 19}
	return (tpc - naturals[step]) / 7
}

// SimplifyAccidental returns a preferred TPC for the same sounding pitch class.
// It collapses double sharps/flats, Cb/Fb, and B#/E# only — it does not
// auto-convert sharps to flats in flat keys.
// midi may be concert or written; pitch class is taken from tpc so transposed
// tpc2 spellings are handled correctly even when midi is concert-only.
func SimplifyAccidental(midi, tpc int) (newTPC int, changed bool) {
	_ = midi
	name := NameFromTPC(tpc)
	pc := midiPCFromTPC(tpc)

	forced := map[string]string{
		"C##": "D", "D##": "E", "F##": "G", "G##": "A", "A##": "B",
		"E##": "F#", "B##": "C#",
		"Cbb": "Bb", "Dbb": "C", "Ebb": "D", "Fbb": "Eb", "Gbb": "F",
		"Abb": "G", "Bbb": "A",
		"Cb": "B", "Fb": "E",
		"B#": "C", "E#": "F",
	}
	if repl, ok := forced[name]; ok {
		return tpcFromNameAndPC(repl, pc), true
	}
	return tpc, false
}

func tpcFromNameAndPC(name string, pc int) int {
	alt := 0
	base := name
	switch {
	case strings.HasSuffix(name, "##"):
		alt = 2
		base = name[:len(name)-2]
	case strings.HasSuffix(name, "#"):
		alt = 1
		base = name[:len(name)-1]
	case strings.HasSuffix(name, "bb"):
		alt = -2
		base = name[:len(name)-2]
	case strings.HasSuffix(name, "b"):
		alt = -1
		base = name[:len(name)-1]
	}
	step := map[string]int{"C": 0, "D": 1, "E": 2, "F": 3, "G": 4, "A": 5, "B": 6}[base]
	tpc := TPCFromStepAlt(step, alt)
	// Octave-agnostic; caller keeps MIDI pitch. Validate pc match; if not, search.
	if midiPCFromTPC(tpc) != pc {
		for _, cand := range EnharmonicTPCs(pc) {
			if NameFromTPC(cand) == name {
				return cand
			}
		}
	}
	return tpc
}

// WrittenMIDI estimates the written (transposed) MIDI pitch.
// MuseScore: sounding = written + transposeChromatic (approx for diatonic wrap).
func WrittenMIDI(concertMIDI, transposeChromatic int) int {
	return concertMIDI - transposeChromatic
}

// BelowStaff reports whether a written MIDI pitch sits under a standard staff.
// clef: "G", "G8va", "G8vb", "F", "PERC".
func BelowStaff(writtenMIDI int, clef string) bool {
	switch clef {
	case "G", "G8va":
		// Treble bottom line E4 = 64; G8va sounds higher but written same staff.
		bottom := 64
		if clef == "G8va" {
			// Written as treble; concert is +12 already handled by caller via WrittenMIDI.
		}
		return writtenMIDI < bottom
	case "G8vb":
		// Tenor sax style: written treble, sounds octave lower — staff still E4 written.
		return writtenMIDI < 64
	case "F":
		return writtenMIDI < 43 // below bottom line G2
	default:
		return false
	}
}

// DefaultClef guesses clef from instrument id attribute.
func DefaultClef(instrumentAttr string) string {
	switch instrumentAttr {
	case "piccolo":
		return "G8va"
	case "tenor-saxophone":
		return "G8vb"
	case "trombone", "baritone-horn", "tuba", "sousaphone":
		return "F"
	case "marching-snare", "marching-tenor-drums", "marching-bass-drums", "marching-cymbals":
		return "PERC"
	default:
		return "G"
	}
}
