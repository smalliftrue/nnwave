package check

import (
	"fmt"
	"sort"
	"strings"

	"nnwave/internal/pitch"
	"nnwave/internal/score"
	"nnwave/internal/template"
)

// Run analyzes the score and returns warnings at or above min severity.
func Run(s *score.Score, min score.Severity) []score.Warning {
	var all []score.Warning
	all = append(all, checkParts(s)...)
	all = append(all, checkDrumMappings(s)...)
	for _, st := range s.Staffs {
		if st.PartIdx < 0 || st.PartIdx >= len(s.Parts) {
			continue
		}
		p := &s.Parts[st.PartIdx]
		all = append(all, checkStaff(s, &st, p)...)
	}
	var out []score.Warning
	for _, w := range all {
		if w.Severity >= min {
			out = append(out, w)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PartName != out[j].PartName {
			return out[i].PartName < out[j].PartName
		}
		if out[i].Measure != out[j].Measure {
			return out[i].Measure < out[j].Measure
		}
		return out[i].Severity > out[j].Severity
	})
	return out
}

func checkParts(s *score.Score) []score.Warning {
	var ws []score.Warning
	counts := map[string]int{}
	for _, p := range s.Parts {
		attr := template.NormalizeInstrument(p.InstrumentAttr)
		counts[attr]++
		if !template.KnownInstruments[p.InstrumentAttr] && !template.KnownInstruments[attr] {
			ws = append(ws, score.Warning{
				PartName: p.DisplayName(),
				Measure:  1,
				Severity: score.Reg,
				Code:     "unknown-part",
				Message:  fmt.Sprintf("part %q (instrument %s) is not in the marching-band template", p.DisplayName(), p.InstrumentAttr),
			})
		}
	}
	for attr, need := range template.RequiredCounts {
		have := counts[attr]
		if have < need {
			ws = append(ws, score.Warning{
				PartName: "SCORE",
				Measure:  1,
				Severity: score.Reg,
				Code:     "missing-part",
				Message:  fmt.Sprintf("template expects %d × %s, score has %d", need, attr, have),
			})
		}
	}
	return ws
}

func checkDrumMappings(s *score.Score) []score.Warning {
	var ws []score.Warning
	for _, p := range s.Parts {
		frag, ok := template.DrumXML(p.InstrumentAttr)
		if !ok {
			continue
		}
		want := parseDrumMeta(frag)
		have := map[int]score.DrumDef{}
		for _, d := range p.Drums {
			have[d.Pitch] = d
		}
		for pitch, w := range want {
			h, exists := have[pitch]
			if !exists {
				ws = append(ws, score.Warning{
					PartName: p.DisplayName(),
					Measure:  1,
					Severity: score.Reg,
					Code:     "drum-mapping",
					Message:  fmt.Sprintf("missing drum pitch %d (%s) in drumset", pitch, w.name),
				})
				continue
			}
			if h.Head != w.head && w.head != "" {
				ws = append(ws, score.Warning{
					PartName: p.DisplayName(),
					Measure:  1,
					Severity: score.Reg,
					Code:     "drum-notehead",
					Message:  fmt.Sprintf("pitch %d (%s) head is %q, template wants %q", pitch, w.name, h.Head, w.head),
				})
			}
			if h.Name != w.name && w.name != "" {
				ws = append(ws, score.Warning{
					PartName: p.DisplayName(),
					Measure:  1,
					Severity: score.Minor,
					Code:     "drum-name",
					Message:  fmt.Sprintf("pitch %d named %q, template wants %q", pitch, h.Name, w.name),
				})
			}
		}
		for pitch := range have {
			if _, ok := want[pitch]; !ok {
				ws = append(ws, score.Warning{
					PartName: p.DisplayName(),
					Measure:  1,
					Severity: score.Minor,
					Code:     "drum-extra",
					Message:  fmt.Sprintf("extra drum pitch %d not in template mapping", pitch),
				})
			}
		}
	}
	return ws
}

type drumMeta struct {
	head string
	name string
}

func parseDrumMeta(frag string) map[int]drumMeta {
	out := map[int]drumMeta{}
	shots := template.ShotPitches(frag)
	_ = shots
	parts := splitDrums(frag)
	for pitch, xml := range parts {
		out[pitch] = drumMeta{
			head: tag(xml, "head"),
			name: tag(xml, "name"),
		}
	}
	return out
}

func splitDrums(frag string) map[int]string {
	out := map[int]string{}
	rest := frag
	for {
		i := strings.Index(rest, "<Drum pitch=\"")
		if i < 0 {
			break
		}
		rest = rest[i:]
		j := strings.Index(rest, "</Drum>")
		if j < 0 {
			break
		}
		block := rest[:j+len("</Drum>")]
		p := 0
		num := rest[len("<Drum pitch=\""):]
		for k := 0; k < len(num) && num[k] >= '0' && num[k] <= '9'; k++ {
			p = p*10 + int(num[k]-'0')
		}
		out[p] = block
		rest = rest[j+len("</Drum>"):]
	}
	return out
}

func tag(xml, name string) string {
	open := "<" + name + ">"
	close := "</" + name + ">"
	i := strings.Index(xml, open)
	if i < 0 {
		return ""
	}
	i += len(open)
	j := strings.Index(xml[i:], close)
	if j < 0 {
		return ""
	}
	return xml[i : i+j]
}

func checkStaff(s *score.Score, st *score.StaffMusic, p *score.Part) []score.Warning {
	var ws []score.Warning
	shotPitches := map[int]bool{}
	if frag, ok := template.DrumXML(p.InstrumentAttr); ok {
		shotPitches = template.ShotPitches(frag)
	}
	for _, d := range p.Drums {
		if containsFold(d.Name, "Shot") || containsFold(d.Name, "Ping") {
			shotPitches[d.Pitch] = true
		}
	}

	for mi, m := range st.Measures {
		measNum := mi + 1
		mlen := score.MeasureLength(s.Division, m.SigN, m.SigD)
		beat := s.Division * 4 / m.SigD
		if beat <= 0 {
			beat = s.Division
		}

		for _, ev := range m.Events {
			if ev.Kind != "chord" {
				continue
			}
			for _, n := range ev.Notes {
				tpc := n.TPC
				if n.HasTPC2 {
					// Prefer written spelling for transposed instruments when checking accidentals on the page.
					tpc = n.TPC2
				}
				ws = append(ws, accidentalWarns(p, measNum, n, tpc, m.Key)...)
				ws = append(ws, rangeWarns(p, measNum, n)...)
				ws = append(ws, underStaffWarn(p, measNum, n)...)

				if shotPitches[n.Pitch] {
					ws = append(ws, shotWarns(p, measNum, ev)...)
				}
			}
			if p.IsPercussion {
				ws = append(ws, percArticAboveWarns(p, measNum, ev)...)
			}
		}

		if m.Pickup {
			continue
		}
		if !score.SupportedMeter(m.SigN, m.SigD) {
			if measureHasChord(m) {
				ws = append(ws, score.Warning{
					PartName: p.DisplayName(), Measure: measNum, Severity: score.Reg,
					Code: "unsupported-meter", Message: "Not in supported time signature.",
				})
			}
			continue
		}
		if !p.IsPercussion {
			// Winds/brass and glockenspiel (pitched non-perc).
			ws = append(ws, exposeThirdBeatWarns(p, measNum, m, s.Division)...)
		}
		if p.IsPercussion {
			ws = append(ws, percDurationWarns(p, measNum, m, beat, mlen)...)
			ws = append(ws, exposeAllBeatsWarns(p, measNum, m, s.Division, mlen)...)
		}
	}
	return ws
}

func measureHasChord(m score.Measure) bool {
	for _, ev := range m.Events {
		if ev.Kind == "chord" {
			return true
		}
	}
	return false
}

func accidentalWarns(p *score.Part, meas int, n score.Note, tpc, key int) []score.Warning {
	var ws []score.Warning
	name := pitch.NameFromTPC(tpc)
	if pitch.IsDoubleAccidental(tpc) || n.Accidental == "accidentalDoubleSharp" || n.Accidental == "accidentalDoubleFlat" {
		ws = append(ws, score.Warning{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Reg,
			Code: "double-accidental", Message: fmt.Sprintf("%s (tpc %d) — avoid double sharps/flats", name, tpc),
		})
	}
	if pitch.IsCFFlat(tpc) || n.Accidental == "accidentalFlat" && (name == "Cb" || name == "Fb") {
		ws = append(ws, score.Warning{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Minor,
			Code: "cf-flat", Message: fmt.Sprintf("%s — prefer B / E instead of C flat / F flat", name),
		})
	}
	if pitch.IsBESharp(tpc) {
		ws = append(ws, score.Warning{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Minor,
			Code: "be-sharp", Message: fmt.Sprintf("%s — prefer C / F instead of B sharp / E sharp", name),
		})
	}
	if pitch.PreferFlat(key) && (name == "C#" || name == "D#" || name == "F#" || name == "G#" || name == "A#" ||
		n.Accidental == "accidentalSharp") {
		// Only flag sharp spellings that have a flat enharmonic (not E#/B# already covered).
		if name != "E#" && name != "B#" && (contains(name, "#") || n.Accidental == "accidentalSharp") {
			ws = append(ws, score.Warning{
				PartName: p.DisplayName(), Measure: meas, Severity: score.Minor,
				Code: "sharp-in-flat-key", Message: fmt.Sprintf("%s in flat key signature — prefer flat spelling", name),
			})
		}
	}
	return ws
}

func rangeWarns(p *score.Part, meas int, n score.Note) []score.Warning {
	if !p.HasPitchRange || p.IsPercussion {
		return nil
	}
	var ws []score.Warning
	if n.Pitch < p.MinPitchP || n.Pitch > p.MaxPitchP {
		ws = append(ws, score.Warning{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Major,
			Code: "outside-total-range",
			Message: fmt.Sprintf("MIDI %d outside professional range [%d–%d]", n.Pitch, p.MinPitchP, p.MaxPitchP),
		})
		return ws
	}
	if n.Pitch < p.MinPitchA || n.Pitch > p.MaxPitchA {
		ws = append(ws, score.Warning{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Reg,
			Code: "outside-comfort-range",
			Message: fmt.Sprintf("MIDI %d outside comfortable range [%d–%d]", n.Pitch, p.MinPitchA, p.MaxPitchA),
		})
	}
	return ws
}

func underStaffWarn(p *score.Part, meas int, n score.Note) []score.Warning {
	// Under-staff warnings apply only to Trumpet 1 / Trumpet 2.
	if p.InstrumentAttr != "bb-trumpet" {
		return nil
	}
	written := pitch.WrittenMIDI(n.Pitch, p.TransposeChromatic)
	if !pitch.BelowStaff(written, p.Clef) {
		return nil
	}
	spell := pitch.NameFromTPC(n.TPC)
	if n.HasTPC2 {
		spell = pitch.NameFromTPC(n.TPC2)
	}
	msg := fmt.Sprintf("written MIDI %d lies under the staff", written)
	if spell == "B" {
		msg = "B natural under staff"
	}
	return []score.Warning{{
		PartName: p.DisplayName(), Measure: meas, Severity: score.Reg,
		Code: "under-staff", Message: msg,
	}}
}

func shotWarns(p *score.Part, meas int, ev score.Event) []score.Warning {
	hasAbove, hasAny := false, false
	for _, a := range ev.Articulations {
		if a == "articMarcatoAbove" {
			hasAbove, hasAny = true, true
		}
		if a == "articMarcatoBelow" {
			hasAny = true
		}
		if containsFold(a, "Marcato") || containsFold(a, "marcato") {
			hasAny = true
		}
	}
	if !hasAny {
		return []score.Warning{{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Reg,
			Code: "shot-no-marcato", Message: "shot note without marcato",
		}}
	}
	if !hasAbove {
		return []score.Warning{{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Reg,
			Code: "shot-marcato-below", Message: "shot marcato should be above (not below)",
		}}
	}
	return nil
}

func percArticAboveWarns(p *score.Part, meas int, ev score.Event) []score.Warning {
	for _, a := range ev.Articulations {
		low := strings.ToLower(a)
		if !strings.Contains(low, "marcato") && !strings.Contains(low, "accent") {
			continue
		}
		if strings.HasSuffix(a, "Below") {
			return []score.Warning{{
				PartName: p.DisplayName(), Measure: meas, Severity: score.Reg,
				Code: "perc-artic-below", Message: "percussion accent/marcato should be above the note",
			}}
		}
	}
	return nil
}

func exposeThirdBeatWarns(p *score.Part, meas int, m score.Measure, division int) []score.Warning {
	third, ok := score.WindExposeTick(division, m.SigN, m.SigD)
	if !ok {
		return nil
	}
	if soundingAcrossForThirdBeat(m, third, division) && !eventStartsAt(m, third) {
		return []score.Warning{{
			PartName: p.DisplayName(), Measure: meas, Severity: score.Minor,
			Code: "third-beat-unexposed", Message: "3rd beat unexposed — split/tie so beat 3 is visible",
		}}
	}
	return nil
}

func exposeAllBeatsWarns(p *score.Part, meas int, m score.Measure, division, mlen int) []score.Warning {
	bounds, ok := score.PercBeatTicks(division, m.SigN, m.SigD, mlen)
	if !ok {
		return nil
	}
	var ws []score.Warning
	for _, b := range bounds {
		if soundingAcrossPlain(m, b, division) && !eventStartsAt(m, b) {
			ws = append(ws, score.Warning{
				PartName: p.DisplayName(), Measure: meas, Severity: score.Minor,
				Code: "beat-unexposed",
				Message: fmt.Sprintf("percussion note/rest crosses beat at tick %d — end on the beat", b),
			})
			break
		}
	}
	return ws
}

func percDurationWarns(p *score.Part, meas int, m score.Measure, beat, mlen int) []score.Warning {
	_ = mlen
	var ws []score.Warning
	for i, ev := range m.Events {
		if ev.Kind != "chord" {
			continue
		}
		// On-beat note followed by rest that completes the same beat → should fill beat.
		if ev.Tick%beat != 0 {
			continue
		}
		endBeat := (ev.Tick/beat)*beat + beat
		if ev.Tick+ev.DurationTicks >= endBeat {
			continue
		}
		if i+1 < len(m.Events) && m.Events[i+1].Kind == "rest" {
			rest := m.Events[i+1]
			if rest.Tick+rest.DurationTicks <= endBeat {
				ws = append(ws, score.Warning{
					PartName: p.DisplayName(), Measure: meas, Severity: score.Minor,
					Code: "perc-fill-duration",
					Message: "note does not fill to full beat duration (use longer note instead of note+rest)",
				})
				break
			}
		}
	}
	return ws
}

func soundingAcross(m score.Measure, tick int) bool {
	for _, ev := range m.Events {
		if ev.Kind != "chord" && ev.Kind != "rest" {
			continue
		}
		if ev.Tick < tick && ev.Tick+ev.DurationTicks > tick {
			return true
		}
	}
	return false
}

// soundingAcrossForThirdBeat ignores notes/rests exempt from third-beat rules
// (long values, or on-beat→on-beat spans).
func soundingAcrossForThirdBeat(m score.Measure, tick, division int) bool {
	for _, ev := range m.Events {
		if ev.Kind != "chord" && ev.Kind != "rest" {
			continue
		}
		if score.SkipWindThirdBeat(ev.Tick, ev.DurationTicks, division, m.SigN, m.SigD) {
			continue
		}
		if ev.Tick < tick && ev.Tick+ev.DurationTicks > tick {
			return true
		}
	}
	return false
}

// soundingAcrossPlain is like soundingAcross but ignores decorated chords
// (rolls, tremolos, articulations, staff text, ties, etc.) and on-beat→on-beat
// spans. Rests are included.
func soundingAcrossPlain(m score.Measure, tick, division int) bool {
	for _, ev := range m.Events {
		if ev.Kind == "chord" {
			if ev.Decorated {
				continue
			}
		} else if ev.Kind != "rest" {
			continue
		}
		if score.SkipPercBeatExpose(ev.Tick, ev.DurationTicks, division, m.SigN, m.SigD) {
			continue
		}
		if ev.Tick < tick && ev.Tick+ev.DurationTicks > tick {
			return true
		}
	}
	return false
}

// eventStartsAt is true when a chord or rest begins exactly on tick (exposes the beat).
func eventStartsAt(m score.Measure, tick int) bool {
	for _, ev := range m.Events {
		if (ev.Kind == "chord" || ev.Kind == "rest") && ev.Tick == tick {
			return true
		}
	}
	return false
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
