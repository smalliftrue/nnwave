package score

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"nnwave/internal/pitch"
)

var (
	rePartBlock = regexp.MustCompile(`(?s)<Part\s+id="([^"]+)">(.*?)</Part>`)
	reStaffInPart = regexp.MustCompile(`(?s)<Staff\b[^>]*>`)
	reDrum = regexp.MustCompile(`(?s)<Drum\s+pitch="(\d+)">(.*?)</Drum>`)
	reStaffMusic = regexp.MustCompile(`(?s)<Staff\s+id="(\d+)">(.*?)</Staff>`)
	reMeasure = regexp.MustCompile(`(?s)<Measure\b([^>]*)>(.*?)</Measure>`)
)

// Load reads and parses an .mscx file.
func Load(path string) (*Score, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

// Parse builds a Score from MSCX bytes.
func Parse(raw []byte) (*Score, error) {
	s := &Score{Raw: raw, Division: 480}
	if m := regexp.MustCompile(`<Division>(\d+)</Division>`).FindSubmatch(raw); len(m) == 2 {
		s.Division, _ = strconv.Atoi(string(m[1]))
	}

	parts := rePartBlock.FindAllSubmatch(raw, -1)
	staffSeq := 0
	for _, pm := range parts {
		p := Part{ID: string(pm[1])}
		body := string(pm[2])
		p.TrackName = firstTag(body, "trackName")
		// Prefer Instrument-scoped names
		instBody, instAttr := instrumentBlock(body)
		p.InstrumentAttr = instAttr
		if instBody != "" {
			bodySrc := instBody
			p.LongName = firstTag(bodySrc, "longName")
			p.ShortName = firstTag(bodySrc, "shortName")
			if tn := firstTag(bodySrc, "trackName"); tn != "" {
				p.TrackName = tn
			}
			p.InstrumentID = firstTag(bodySrc, "instrumentId")
			if v := firstTag(bodySrc, "minPitchP"); v != "" {
				p.MinPitchP, _ = strconv.Atoi(v)
				p.MaxPitchP, _ = strconv.Atoi(firstTag(bodySrc, "maxPitchP"))
				p.MinPitchA, _ = strconv.Atoi(firstTag(bodySrc, "minPitchA"))
				p.MaxPitchA, _ = strconv.Atoi(firstTag(bodySrc, "maxPitchA"))
				p.HasPitchRange = true
			}
			if v := firstTag(bodySrc, "transposeChromatic"); v != "" {
				p.TransposeChromatic, _ = strconv.Atoi(v)
			}
			if v := firstTag(bodySrc, "transposeDiatonic"); v != "" {
				p.TransposeDiatonic, _ = strconv.Atoi(v)
			}
			p.UseDrumset = strings.Contains(bodySrc, "<useDrumset>1</useDrumset>")
			for _, dm := range reDrum.FindAllStringSubmatch(bodySrc, -1) {
				pitchN, _ := strconv.Atoi(dm[1])
				inner := dm[2]
				p.Drums = append(p.Drums, DrumDef{
					Pitch: pitchN,
					Head:  firstTag(inner, "head"),
					Name:  firstTag(inner, "name"),
					Line:  atoiDefault(firstTag(inner, "line"), 0),
					Voice: atoiDefault(firstTag(inner, "voice"), 0),
					XML:   dm[0],
				})
			}
		}
		if p.LongName == "" {
			p.LongName = p.TrackName
		}
		p.Clef = pitch.DefaultClef(p.InstrumentAttr)
		// Unpitched batterie / drumset only — glockenspiel is pitched and excluded.
		p.IsPercussion = p.UseDrumset || strings.HasPrefix(p.InstrumentAttr, "marching-") ||
			p.InstrumentAttr == "drumset"
		p.IsWindBrass = !p.IsPercussion && p.InstrumentAttr != "glockenspiel"
		// Staff elements inside Part declare staff linkage; musical Staff id order matches Part order.
		nStaff := len(reStaffInPart.FindAllStringIndex(body, -1))
		if nStaff == 0 {
			nStaff = 1
		}
		for i := 0; i < nStaff; i++ {
			staffSeq++
			p.StaffIDs = append(p.StaffIDs, strconv.Itoa(staffSeq))
		}
		s.Parts = append(s.Parts, p)
	}

	// Musical staffs
	for _, sm := range reStaffMusic.FindAllSubmatchIndex(raw, -1) {
		id := string(raw[sm[2]:sm[3]])
		body := raw[sm[4]:sm[5]]
		partIdx := -1
		for i, p := range s.Parts {
			for _, sid := range p.StaffIDs {
				if sid == id {
					partIdx = i
					break
				}
			}
			if partIdx >= 0 {
				break
			}
		}
		st := StaffMusic{ID: id, PartIdx: partIdx}
		key := 0
		sigN, sigD := 4, 4
		measIdx := 0
		for _, mm := range reMeasure.FindAllSubmatchIndex(body, -1) {
			attrs := string(body[mm[2]:mm[3]])
			mbody := body[mm[4]:mm[5]]
			measAbsStart := sm[4] + mm[4]
			if k := firstTagBytes(mbody, "concertKey"); k != "" {
				key, _ = strconv.Atoi(k)
			}
			if n := firstTagBytes(mbody, "sigN"); n != "" {
				sigN, _ = strconv.Atoi(n)
			}
			if d := firstTagBytes(mbody, "sigD"); d != "" {
				sigD, _ = strconv.Atoi(d)
			}
			mlen := MeasureLength(s.Division, sigN, sigD)
			lenAttr := attrOf("<x "+attrs+">", "len")
			// Pickup / irregular short bars: MuseScore writes len="N/D" when actual
			// duration differs from the time signature (classic pickup mark).
			pickup := lenAttr != "" ||
				strings.Contains(string(mbody), "<irregular>1</irregular>") ||
				bytes.Contains(mbody, []byte("<irregular/>"))
			meas := Measure{Index: measIdx, SigN: sigN, SigD: sigD, Key: key, LenAttr: lenAttr, Pickup: pickup}
			meas.Events = parseVoiceEvents(raw, mbody, measAbsStart, s.Division, mlen)
			meas.StaffTextTicks = staffTextTicks(extractFirstVoiceBytes(mbody), s.Division, mlen)
			for i := range meas.Events {
				if meas.Events[i].Kind != "chord" {
					continue
				}
				if hasStaffTextAt(meas.StaffTextTicks, meas.Events[i].Tick) {
					meas.Events[i].Decorated = true
				}
			}
			st.Measures = append(st.Measures, meas)
			measIdx++
		}
		s.Staffs = append(s.Staffs, st)
	}
	return s, nil
}

func instrumentBlock(partBody string) (inner, idAttr string) {
	idx := strings.Index(partBody, "<Instrument")
	if idx < 0 {
		return "", ""
	}
	rest := partBody[idx:]
	end := strings.Index(rest, "</Instrument>")
	if end < 0 {
		return "", ""
	}
	block := rest[:end+len("</Instrument>")]
	idAttr = attrOf(block, "id")
	// strip outer tags
	gt := strings.Index(block, ">")
	inner = block[gt+1 : len(block)-len("</Instrument>")]
	return inner, idAttr
}

func parseVoiceEvents(raw, mbody []byte, measAbsStart, division, mlen int) []Event {
	voice, rel := extractFirstVoice(mbody)
	if voice == nil {
		return nil
	}
	voiceAbs := measAbsStart + rel
	tick := 0
	return parseEventsRegex(raw, voice, voiceAbs, division, mlen, &tick)
}

func extractFirstVoiceBytes(mbody []byte) []byte {
	voice, _ := extractFirstVoice(mbody)
	return voice
}

// extractFirstVoice returns the inner bytes of the first <voice> and the
// offset of that inner content within mbody.
func extractFirstVoice(mbody []byte) ([]byte, int) {
	start := bytes.Index(mbody, []byte("<voice>"))
	if start < 0 {
		return nil, -1
	}
	inner := start + len("<voice>")
	end := bytes.Index(mbody[inner:], []byte("</voice>"))
	if end < 0 {
		return nil, -1
	}
	return mbody[inner : inner+end], inner
}

func staffTextTicks(voice []byte, division, mlen int) []int {
	if voice == nil {
		return nil
	}
	var ticks []int
	t := 0
	re := regexp.MustCompile(`(?s)<(Chord|Rest|StaffText)\b`)
	for _, loc := range re.FindAllSubmatchIndex(voice, -1) {
		tag := string(voice[loc[2]:loc[3]])
		switch tag {
		case "StaffText":
			ticks = append(ticks, t)
		case "Chord", "Rest":
			// Find matching end to read duration.
			open := loc[0]
			endTag := "</" + tag + ">"
			closeRel := bytes.Index(voice[open:], []byte(endTag))
			if closeRel < 0 {
				continue
			}
			block := voice[open : open+closeRel]
			dtype := firstTagBytes(block, "durationType")
			dots := atoiDefault(firstTagBytes(block, "dots"), 0)
			t += DurationTicks(division, dtype, dots, mlen)
		}
	}
	return ticks
}

func hasStaffTextAt(ticks []int, tick int) bool {
	for _, t := range ticks {
		if t == tick {
			return true
		}
	}
	return false
}

func parseEventsRegex(raw, voice []byte, voiceAbs, division, mlen int, tick *int) []Event {
	var events []Event
	t := 0
	reCR := regexp.MustCompile(`(?s)<(Chord|Rest)\b[^>]*>(.*?)</(Chord|Rest)>`)
	for _, loc := range reCR.FindAllSubmatchIndex(voice, -1) {
		kind := strings.ToLower(string(voice[loc[2]:loc[3]]))
		inner := voice[loc[4]:loc[5]]
		absStart := voiceAbs + loc[0]
		absEnd := voiceAbs + loc[1]
		dtype := firstTagBytes(inner, "durationType")
		dots := atoiDefault(firstTagBytes(inner, "dots"), 0)
		dur := DurationTicks(division, dtype, dots, mlen)
		ev := Event{
			Kind:          kind,
			Tick:          t,
			DurationTicks: dur,
			DurationType:  dtype,
			Dots:          dots,
			StemDir:       firstTagBytes(inner, "StemDirection"),
			RawStart:      absStart,
			RawEnd:        absEnd,
		}
		if kind == "chord" {
			ev.Notes = parseNotes(inner)
			ev.Articulations = parseArticulations(inner)
			full := string(voice[loc[0]:loc[1]])
			ev.Decorated = len(ev.Articulations) > 0 || ChordXMLDecorated(full)
		}
		events = append(events, ev)
		t += dur
	}
	_ = raw
	*tick = t
	return events
}

func parseNotes(chordInner []byte) []Note {
	reNote := regexp.MustCompile(`(?s)<Note\b[^>]*>(.*?)</Note>`)
	var notes []Note
	for _, nm := range reNote.FindAllSubmatch(chordInner, -1) {
		inner := string(nm[1])
		n := Note{
			Pitch: atoiDefault(firstTag(inner, "pitch"), 0),
			TPC:   atoiDefault(firstTag(inner, "tpc"), 14),
			Head:  firstTag(inner, "head"),
		}
		if v := firstTag(inner, "tpc2"); v != "" {
			n.TPC2, _ = strconv.Atoi(v)
			n.HasTPC2 = true
		}
		if a := regexp.MustCompile(`(?s)<Accidental>.*?<subtype>(.*?)</subtype>`).FindStringSubmatch(inner); len(a) == 2 {
			n.Accidental = a[1]
		}
		if strings.Contains(inner, `<Spanner type="Tie">`) {
			if strings.Contains(inner, "<next>") {
				n.TieStart = true
			}
			if strings.Contains(inner, "<prev>") {
				n.TieEnd = true
			}
		}
		notes = append(notes, n)
	}
	return notes
}

func parseArticulations(inner []byte) []string {
	re := regexp.MustCompile(`(?s)<Articulation>.*?<subtype>(.*?)</subtype>`)
	var out []string
	for _, m := range re.FindAllSubmatch(inner, -1) {
		out = append(out, string(m[1]))
	}
	return out
}

func firstTag(s, tag string) string {
	re := regexp.MustCompile(`(?s)<` + tag + `>(.*?)</` + tag + `>`)
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func firstTagBytes(b []byte, tag string) string {
	return firstTag(string(b), tag)
}

func attrOf(block, name string) string {
	re := regexp.MustCompile(name + `="([^"]*)"`)
	m := re.FindStringSubmatch(block)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func atoiDefault(s string, d int) int {
	if s == "" {
		return d
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return d
	}
	return v
}

// PartName returns a display label for a part.
func (p Part) DisplayName() string {
	if p.LongName != "" {
		return p.LongName
	}
	return p.TrackName
}

// FindPartForStaff returns the part owning staff id.
func (s *Score) FindPartForStaff(staffID string) *Part {
	for i := range s.Parts {
		for _, sid := range s.Parts[i].StaffIDs {
			if sid == staffID {
				return &s.Parts[i]
			}
		}
	}
	return nil
}

// WriteRaw writes current Raw bytes to path.
func (s *Score) WriteRaw(path string) error {
	return os.WriteFile(path, s.Raw, 0o644)
}

// ReplaceRange replaces s.Raw[start:end] with repl and shifts nothing in model
// (caller should re-parse if needed). Returns new end index.
func (s *Score) ReplaceRange(start, end int, repl []byte) {
	var b bytes.Buffer
	b.Grow(len(s.Raw) - (end - start) + len(repl))
	b.Write(s.Raw[:start])
	b.Write(repl)
	b.Write(s.Raw[end:])
	s.Raw = b.Bytes()
}

// FormatWarning prints a warning line.
func FormatWarning(w Warning) string {
	return fmt.Sprintf("[%s] %s measure %d: %s — %s",
		w.Severity.String(), w.PartName, w.Measure, w.Code, w.Message)
}
