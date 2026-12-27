package fixacc

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"nnwave/internal/pitch"
	"nnwave/internal/report"
	"nnwave/internal/score"
	"nnwave/internal/template"
)

// Apply rewrites doubles / Cb Fb / E# B#, ensures snare shots have marcato,
// and moves percussion accents/marcatos above the note.
func Apply(s *score.Score, scope score.PartScope) ([]report.Change, error) {
	type edit struct {
		start, end int
		repl       string
		change     report.Change
	}
	var edits []edit

	for si := range s.Staffs {
		st := &s.Staffs[si]
		if st.PartIdx < 0 || st.PartIdx >= len(s.Parts) {
			continue
		}
		p := &s.Parts[st.PartIdx]
		if !p.InScope(scope) {
			continue
		}

		shotPitches := map[int]bool{}
		if p.InstrumentAttr == "marching-snare" {
			if frag, ok := template.DrumXML(p.InstrumentAttr); ok {
				shotPitches = template.ShotPitches(frag)
			}
			for _, d := range p.Drums {
				if strings.Contains(d.Name, "Shot") || strings.Contains(d.Name, "Ping") {
					shotPitches[d.Pitch] = true
				}
			}
		}

		for mi := range st.Measures {
			m := &st.Measures[mi]
			measNum := mi + 1
			for _, ev := range m.Events {
				if ev.Kind != "chord" || ev.RawStart < 0 {
					continue
				}
				xml := string(s.Raw[ev.RawStart:ev.RawEnd])
				newXML := xml
				var details []string

				if !p.IsPercussion {
					fixed, msgs := rewriteChordAccidentals(newXML)
					if len(msgs) > 0 {
						newXML = fixed
						details = append(details, msgs...)
					}
				}

				if p.IsPercussion {
					fixed, msgs := ensureAccentsMarcatosAbove(newXML)
					if len(msgs) > 0 {
						newXML = fixed
						details = append(details, msgs...)
					}
					if p.InstrumentAttr == "marching-snare" && chordHasShot(ev, shotPitches) {
						fixed, msgs := ensureMarcatoPresent(newXML)
						if len(msgs) > 0 {
							newXML = fixed
							details = append(details, msgs...)
						}
					}
				}

				if newXML != xml && len(details) > 0 {
					edits = append(edits, edit{
						start: ev.RawStart,
						end:   ev.RawEnd,
						repl:  newXML,
						change: report.Change{
							Command: "fixacc",
							Part:    p.DisplayName(),
							Measure: measNum,
							Detail:  strings.Join(details, "; "),
						},
					})
				}
			}
		}
	}

	var changes []report.Change
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		s.ReplaceRange(e.start, e.end, []byte(e.repl))
		changes = append(changes, e.change)
	}
	for i, j := 0, len(changes)-1; i < j; i, j = i+1, j-1 {
		changes[i], changes[j] = changes[j], changes[i]
	}
	return changes, nil
}

func chordHasShot(ev score.Event, shots map[int]bool) bool {
	for _, n := range ev.Notes {
		if shots[n.Pitch] {
			return true
		}
	}
	return false
}

// belowToAbove maps MuseScore articulation subtypes that must sit above on perc.
var belowToAbove = map[string]string{
	"articMarcatoBelow":    "articMarcatoAbove",
	"articAccentBelow":     "articAccentAbove",
	"articSoftAccentBelow": "articSoftAccentAbove",
}

// accentMarcatoSubtype reports whether subtype is an accent/marcato (any placement).
func accentMarcatoSubtype(sub string) bool {
	s := strings.ToLower(sub)
	return strings.Contains(s, "marcato") || strings.Contains(s, "accent")
}

func ensureAccentsMarcatosAbove(chord string) (string, []string) {
	var msgs []string
	out := chord
	reArt := regexp.MustCompile(`(?s)<Articulation>(.*?)</Articulation>`)
	out = reArt.ReplaceAllStringFunc(out, func(block string) string {
		sub := regexp.MustCompile(`<subtype>(.*?)</subtype>`).FindStringSubmatch(block)
		if len(sub) < 2 {
			return block
		}
		name := sub[1]
		if !accentMarcatoSubtype(name) {
			return block
		}
		changed := false
		if above, ok := belowToAbove[name]; ok {
			block = strings.Replace(block, "<subtype>"+name+"</subtype>", "<subtype>"+above+"</subtype>", 1)
			name = above
			changed = true
		}
		// MuseScore: ArticulationAnchor TOP=0, BOTTOM=1, AUTO=2.
		// AUTO accents on up-stem perc sit at the notehead (below); force TOP.
		if strings.Contains(block, "<anchor>") {
			reAnc := regexp.MustCompile(`<anchor>\d+</anchor>`)
			if !strings.Contains(block, "<anchor>0</anchor>") {
				block = reAnc.ReplaceAllString(block, "<anchor>0</anchor>")
				changed = true
			}
		} else {
			block = strings.Replace(block, "</subtype>", "</subtype>\n              <anchor>0</anchor>", 1)
			changed = true
		}
		// Explicit down direction would keep the glyph/placement below.
		if strings.Contains(block, "<direction>down</direction>") {
			block = strings.Replace(block, "<direction>down</direction>", "<direction>up</direction>", 1)
			changed = true
		}
		if changed {
			msgs = append(msgs, fmt.Sprintf("moved %s above the note", shortArticName(name)))
		}
		return block
	})
	return out, msgs
}

func shortArticName(subtype string) string {
	switch {
	case strings.Contains(strings.ToLower(subtype), "marcato"):
		return "marcato"
	case strings.Contains(strings.ToLower(subtype), "softaccent"):
		return "soft accent"
	case strings.Contains(strings.ToLower(subtype), "accent"):
		return "accent"
	default:
		return subtype
	}
}

func ensureMarcatoPresent(chord string) (string, []string) {
	if strings.Contains(chord, "articMarcatoAbove") || strings.Contains(chord, "articMarcatoBelow") {
		// Below case already handled by ensureAccentsMarcatosAbove when ordered first.
		if strings.Contains(chord, "articMarcatoAbove") {
			return chord, nil
		}
	}
	art := `            <Articulation>
              <subtype>articMarcatoAbove</subtype>
              <anchor>0</anchor>
              </Articulation>
`
	out := chord
	switch {
	case strings.Contains(out, "<StemDirection>"):
		out = strings.Replace(out, "<StemDirection>", art+"            <StemDirection>", 1)
	case strings.Contains(out, "<Note"):
		out = strings.Replace(out, "<Note", art+"            <Note", 1)
	default:
		out = strings.Replace(out, "</Chord>", art+"            </Chord>", 1)
	}
	return out, []string{"added marcato above shot"}
}

func rewriteChordAccidentals(chord string) (string, []string) {
	var msgs []string
	reNote := regexp.MustCompile(`(?s)<Note\b[^>]*>.*?</Note>`)
	out := reNote.ReplaceAllStringFunc(chord, func(note string) string {
		pitchV := tagInt(note, "pitch")
		tpc := tagInt(note, "tpc")
		tpc2, has2 := tagIntOK(note, "tpc2")

		newTPC, ch := pitch.SimplifyAccidental(pitchV, tpc)
		newNote := note
		if ch {
			msgs = append(msgs, fmt.Sprintf("respell %s → %s", pitch.NameFromTPC(tpc), pitch.NameFromTPC(newTPC)))
			newNote = setTag(newNote, "tpc", strconv.Itoa(newTPC))
			newNote = stripAccidental(newNote)
		}
		if has2 {
			new2, ch2 := pitch.SimplifyAccidental(pitchV, tpc2)
			if ch2 {
				msgs = append(msgs, fmt.Sprintf("respell written %s → %s", pitch.NameFromTPC(tpc2), pitch.NameFromTPC(new2)))
				newNote = setTag(newNote, "tpc2", strconv.Itoa(new2))
				newNote = stripAccidental(newNote)
			}
		}
		if strings.Contains(newNote, "accidentalDoubleSharp") || strings.Contains(newNote, "accidentalDoubleFlat") {
			newNote = stripAccidental(newNote)
			msgs = append(msgs, "stripped explicit double accidental")
		}
		return newNote
	})
	return out, msgs
}

func tagInt(xml, name string) int {
	v, _ := tagIntOK(xml, name)
	return v
}

func tagIntOK(xml, name string) (int, bool) {
	re := regexp.MustCompile(`<` + name + `>([-0-9]+)</` + name + `>`)
	m := re.FindStringSubmatch(xml)
	if len(m) < 2 {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

func setTag(xml, name, val string) string {
	re := regexp.MustCompile(`<` + name + `>.*?</` + name + `>`)
	return re.ReplaceAllString(xml, "<"+name+">"+val+"</"+name+">")
}

func stripAccidental(note string) string {
	re := regexp.MustCompile(`(?s)\s*<Accidental>.*?</Accidental>`)
	return re.ReplaceAllString(note, "")
}

// PatchPercussionExcerpts forces accents/marcatos above in linked percussion
// excerpt .mscx files inside an extracted mscz work directory.
func PatchPercussionExcerpts(workDir string) (int, error) {
	exDir := filepath.Join(workDir, "Excerpts")
	entries, err := os.ReadDir(exDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	patched := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if !strings.Contains(name, "snare") && !strings.Contains(name, "tenor") &&
			!strings.Contains(name, "bass") && !strings.Contains(name, "cymbal") {
			continue
		}
		mscxPath := ""
		sub, err := os.ReadDir(filepath.Join(exDir, e.Name()))
		if err != nil {
			return patched, err
		}
		for _, f := range sub {
			if strings.HasSuffix(strings.ToLower(f.Name()), ".mscx") {
				mscxPath = filepath.Join(exDir, e.Name(), f.Name())
				break
			}
		}
		if mscxPath == "" {
			continue
		}
		raw, err := os.ReadFile(mscxPath)
		if err != nil {
			return patched, err
		}
		out, n := patchAllAccentMarcatoAbove(string(raw))
		if n == 0 {
			continue
		}
		if err := os.WriteFile(mscxPath, []byte(out), 0o644); err != nil {
			return patched, err
		}
		patched++
	}
	return patched, nil
}

func patchAllAccentMarcatoAbove(xml string) (string, int) {
	n := 0
	reChord := regexp.MustCompile(`(?s)<Chord\b[^>]*>.*?</Chord>`)
	out := reChord.ReplaceAllStringFunc(xml, func(chord string) string {
		fixed, msgs := ensureAccentsMarcatosAbove(chord)
		if len(msgs) > 0 {
			n += len(msgs)
			return fixed
		}
		return chord
	})
	return out, n
}
