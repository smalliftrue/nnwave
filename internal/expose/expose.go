package expose

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"nnwave/internal/report"
	"nnwave/internal/score"
)

type edit struct {
	start, end int
	repl       string
	change     report.Change
}

// Apply exposes beat-3 (non-percussion, including glock) or all beats
// (percussion) in supported meters only: 4/4, cut time (2/2), and 12/8.
// Pickup measures are skipped. Unsupported non-pickup meters report
// "Not in supported time signature."
//
// Non-perc: split spanning notes and tie so sounding duration is preserved.
// Percussion: shorten plain notes that cross a beat so they end on that beat;
// decorated notes (rolls, tremolos, articulations, staff text, ties, etc.)
// are left alone.
func Apply(s *score.Score, scope score.PartScope) ([]report.Change, error) {
	var edits []edit
	var changes []report.Change
	unsupportedReported := map[string]bool{}

	for si := range s.Staffs {
		st := &s.Staffs[si]
		if st.PartIdx < 0 || st.PartIdx >= len(s.Parts) {
			continue
		}
		p := &s.Parts[st.PartIdx]
		if !p.InScope(scope) {
			continue
		}
		for mi := range st.Measures {
			m := &st.Measures[mi]
			if m.Pickup {
				continue
			}
			mlen := score.MeasureLength(s.Division, m.SigN, m.SigD)
			measNum := mi + 1

			var bounds []int
			perc := false
			if p.IsPercussion {
				b, ok := score.PercBeatTicks(s.Division, m.SigN, m.SigD, mlen)
				if !ok {
					reportUnsupported(m, p.DisplayName(), measNum, unsupportedReported)
					continue
				}
				bounds = b
				perc = true
			} else {
				// Non-perc includes winds/brass and glockenspiel.
				tick, ok := score.WindExposeTick(s.Division, m.SigN, m.SigD)
				if !ok {
					reportUnsupported(m, p.DisplayName(), measNum, unsupportedReported)
					continue
				}
				bounds = []int{tick}
			}

			for ei, ev := range m.Events {
				if ev.Kind != "chord" && ev.Kind != "rest" {
					continue
				}
				if ev.RawStart < 0 || ev.RawEnd <= ev.RawStart {
					continue
				}
				xml := string(s.Raw[ev.RawStart:ev.RawEnd])

				var hits []int
				for _, b := range bounds {
					if ev.Tick < b && ev.Tick+ev.DurationTicks > b {
						hits = append(hits, b)
					}
				}
				if len(hits) == 0 {
					continue
				}
				sort.Ints(hits)

				var repl string
				var detail string
				var follow []edit
				if perc {
					// On-beat→on-beat notes/rests are left alone.
					if score.SkipPercBeatExpose(ev.Tick, ev.DurationTicks, s.Division, m.SigN, m.SigD) {
						continue
					}
					if ev.Kind == "chord" {
						// Rolls / tremolos / articulations / staff text / ties / etc.
						if ev.Decorated || score.ChordXMLDecorated(xml) {
							continue
						}
						repl = shortenPercEventXML(xml, ev, hits[0], s.Division)
						if repl != xml && repl != "" {
							detail = fmt.Sprintf("shortened plain note crossing beat at tick %d; filled remainder with rests", hits[0])
						}
					} else {
						repl = shortenPercEventXML(xml, ev, hits[0], s.Division)
						if repl != xml && repl != "" {
							detail = fmt.Sprintf("split rest crossing beat at tick %d", hits[0])
						}
					}
				} else {
					// Long values and on-beat→on-beat spans are excluded (notes and rests).
					if score.SkipWindThirdBeat(ev.Tick, ev.DurationTicks, s.Division, m.SigN, m.SigD) {
						continue
					}
					if ev.Kind == "rest" {
						repl = splitRestXML(xml, ev, hits, s.Division)
						if repl != xml && repl != "" {
							detail = fmt.Sprintf("split rest to expose beat at tick %d", hits[0])
						}
					} else {
						var lastDur int
						repl, lastDur = splitChordXML(xml, ev, hits, s.Division)
						if repl != xml && repl != "" {
							detail = fmt.Sprintf("split/tied note to expose beat at tick %d", hits[0])
							if chordHasOutboundTie(xml) && lastDur > 0 && lastDur != ev.DurationTicks {
								follow = continuationTieFixes(s, st, mi, ei, ev, lastDur)
							}
						}
					}
				}
				if repl == "" || repl == xml {
					continue
				}
				ch := report.Change{
					Command: "expose",
					Part:    p.DisplayName(),
					Measure: measNum,
					Detail:  detail,
				}
				edits = append(edits, edit{ev.RawStart, ev.RawEnd, repl, ch})
				edits = append(edits, follow...)
			}
		}
	}

	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		s.ReplaceRange(e.start, e.end, []byte(e.repl))
		if e.change.Command != "" {
			changes = append(changes, e.change)
		}
	}
	// changes were appended reverse; flip for chronological log
	for i, j := 0, len(changes)-1; i < j; i, j = i+1, j-1 {
		changes[i], changes[j] = changes[j], changes[i]
	}
	return changes, nil
}

func reportUnsupported(m *score.Measure, part string, measNum int, seen map[string]bool) {
	key := fmt.Sprintf("%d/%d", m.SigN, m.SigD)
	if seen[key] {
		return
	}
	seen[key] = true
	fmt.Fprintf(os.Stderr, "nnwave expose: %s measure %d (%s): Not in supported time signature.\n",
		part, measNum, key)
}

// shortenPercEventXML truncates a percussion chord or rest so it ends on the
// first crossed beat and fills the cut-off duration with rests (no ties).
func shortenPercEventXML(orig string, ev score.Event, beatTick, division int) string {
	newDur := beatTick - ev.Tick
	if newDur <= 0 || newDur >= ev.DurationTicks {
		return orig
	}
	restDur := ev.DurationTicks - newDur
	dt, dots, ok := score.TypeDotsForTicks(division, newDur)
	if !ok {
		return orig
	}
	restParts, ok := durationParts(division, restDur)
	if !ok {
		return orig
	}
	head := setDuration(orig, dt, dots)
	var b strings.Builder
	b.WriteString(head)
	for _, rp := range restParts {
		fmt.Fprintf(&b, "\n          <Rest>\n")
		if rp.dots > 0 {
			fmt.Fprintf(&b, "            <dots>%d</dots>\n", rp.dots)
		}
		fmt.Fprintf(&b, "            <durationType>%s</durationType>\n", rp.dtype)
		b.WriteString("            </Rest>")
	}
	return b.String()
}

// splitRestXML splits a rest at beat bounds into successive rests (no ties).
func splitRestXML(orig string, ev score.Event, bounds []int, division int) string {
	ends := append(append([]int{}, bounds...), ev.Tick+ev.DurationTicks)
	cursor := ev.Tick
	var parts []string
	for _, end := range ends {
		if end <= cursor {
			continue
		}
		dur := end - cursor
		dt, dots, ok := score.TypeDotsForTicks(division, dur)
		if !ok {
			return orig
		}
		parts = append(parts, setDuration(orig, dt, dots))
		cursor = end
	}
	if len(parts) < 2 {
		return orig
	}
	return strings.Join(parts, "\n          ")
}

type durPart struct {
	dtype string
	dots  int
}

// durationParts breaks ticks into notatable rest values (greedy, optional dot).
func durationParts(division, ticks int) ([]durPart, bool) {
	if ticks <= 0 {
		return nil, true
	}
	if dtype, dots, ok := score.TypeDotsForTicks(division, ticks); ok {
		return []durPart{{dtype: dtype, dots: dots}}, true
	}
	var out []durPart
	remaining := ticks
	bases := []struct {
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
	for remaining > 0 {
		progress := false
		for _, c := range bases {
			take := c.base
			dots := 0
			if c.base+c.base/2 <= remaining && c.base/2 > 0 {
				take = c.base + c.base/2
				dots = 1
			}
			if take <= remaining && c.base <= remaining {
				if dots == 0 && c.base > remaining {
					continue
				}
				if dots == 0 {
					take = c.base
				}
				if take > remaining {
					continue
				}
				out = append(out, durPart{dtype: c.name, dots: dots})
				remaining -= take
				progress = true
				break
			}
		}
		if !progress {
			return nil, false
		}
	}
	return out, true
}

// splitChordXML splits a spanning chord at bounds and returns the replacement
// XML plus the duration (ticks) of the final piece (needed to rescale outbound ties).
func splitChordXML(orig string, ev score.Event, bounds []int, division int) (string, int) {
	inbound := extractTieSpanners(orig, true)
	outbound := extractTieSpanners(orig, false)

	ends := append(append([]int{}, bounds...), ev.Tick+ev.DurationTicks)
	cursor := ev.Tick
	type piece struct {
		xml string
		dur int
	}
	var pieces []piece
	idx := 0
	for _, end := range ends {
		if end <= cursor {
			continue
		}
		dur := end - cursor
		dt, dots, ok := score.TypeDotsForTicks(division, dur)
		if !ok {
			return orig, 0
		}
		chunk := orig
		chunk = setDuration(chunk, dt, dots)
		chunk = stripEids(chunk)
		if idx > 0 {
			chunk = stripArticulations(chunk)
		}
		pieces = append(pieces, piece{xml: chunk, dur: dur})
		cursor = end
		idx++
	}
	if len(pieces) < 2 {
		return orig, 0
	}
	var out []string
	for i, p := range pieces {
		hasNext := i < len(pieces)-1
		isCont := i > 0
		prevDur := 0
		if isCont {
			prevDur = pieces[i-1].dur
		}
		chunk := rewriteTies(p.xml, p.dur, prevDur, division, isCont, hasNext)
		if i == 0 {
			chunk = injectTieSpanners(chunk, inbound)
		}
		if i == len(pieces)-1 {
			chunk = injectTieSpanners(chunk, rescaleOutboundTies(outbound, p.dur, division))
		}
		out = append(out, chunk)
	}
	return strings.Join(out, "\n          "), pieces[len(pieces)-1].dur
}

func chordHasOutboundTie(chord string) bool {
	return len(extractTieSpanners(chord, false)) > 0
}

// extractTieSpanners returns Tie Spanner blocks that are inbound (prev) or outbound (next).
func extractTieSpanners(chord string, inbound bool) []string {
	re := regexp.MustCompile(`(?s)\s*<Spanner type="Tie">.*?</Spanner>`)
	var out []string
	for _, m := range re.FindAllString(chord, -1) {
		hasPrev := strings.Contains(m, "<prev>")
		hasNext := strings.Contains(m, "<next>")
		if inbound && hasPrev {
			out = append(out, m)
		}
		if !inbound && hasNext {
			out = append(out, m)
		}
	}
	return out
}

func rescaleOutboundTies(spanners []string, newDur, division int) []string {
	frac := ticksToFrac(newDur, division)
	reFrac := regexp.MustCompile(`<fractions>[^<]*</fractions>`)
	var out []string
	for _, sp := range spanners {
		// Only rewrite the next-location fraction (duration of this note).
		if strings.Contains(sp, "<next>") {
			sp = reFrac.ReplaceAllString(sp, "<fractions>"+frac+"</fractions>")
		}
		out = append(out, sp)
	}
	return out
}

func injectTieSpanners(chord string, spanners []string) string {
	if len(spanners) == 0 {
		return chord
	}
	reNote := regexp.MustCompile(`(?s)(<Note\b[^>]*>)`)
	first := true
	return reNote.ReplaceAllStringFunc(chord, func(open string) string {
		if !first {
			return open
		}
		first = false
		return open + strings.Join(spanners, "")
	})
}

// continuationTieFixes finds the next tied-to chord after ev and rewrites
// its prev-tie fractions from -oldDur to -newLastDur so cross-bar ties survive.
func continuationTieFixes(s *score.Score, st *score.StaffMusic, measIdx, eventIdx int, ev score.Event, newLastDur int) []edit {
	oldFrac := ticksToFrac(ev.DurationTicks, s.Division)
	newFrac := ticksToFrac(newLastDur, s.Division)
	if oldFrac == newFrac {
		return nil
	}
	pitches := map[int]bool{}
	for _, n := range ev.Notes {
		if n.TieStart {
			pitches[n.Pitch] = true
		}
	}
	if len(pitches) == 0 {
		for _, n := range ev.Notes {
			pitches[n.Pitch] = true
		}
	}
	oldPrev := "-" + oldFrac
	newPrev := "-" + newFrac
	for mi := measIdx; mi < len(st.Measures); mi++ {
		startEi := 0
		if mi == measIdx {
			startEi = eventIdx + 1
		}
		m := &st.Measures[mi]
		for ei := startEi; ei < len(m.Events); ei++ {
			nxt := m.Events[ei]
			if nxt.Kind != "chord" || nxt.RawStart < 0 || nxt.RawEnd <= nxt.RawStart {
				continue
			}
			matched := false
			for _, n := range nxt.Notes {
				if n.TieEnd && pitches[n.Pitch] {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
			xml := string(s.Raw[nxt.RawStart:nxt.RawEnd])
			if !strings.Contains(xml, oldPrev) {
				// Still try a generic prev-fraction rewrite inside Tie spanners.
				patched := rescaleInboundPrevFractions(xml, newPrev)
				if patched == xml {
					return nil
				}
				return []edit{{start: nxt.RawStart, end: nxt.RawEnd, repl: patched}}
			}
			patched := strings.Replace(xml, "<fractions>"+oldPrev+"</fractions>", "<fractions>"+newPrev+"</fractions>", 1)
			if patched == xml {
				return nil
			}
			return []edit{{start: nxt.RawStart, end: nxt.RawEnd, repl: patched}}
		}
	}
	return nil
}

func rescaleInboundPrevFractions(chord, newPrev string) string {
	re := regexp.MustCompile(`(?s)(<Spanner type="Tie">\s*<prev>\s*<location>\s*)<fractions>[^<]*</fractions>`)
	return re.ReplaceAllString(chord, `${1}<fractions>`+newPrev+`</fractions>`)
}

func setDuration(chord string, dtype string, dots int) string {
	re := regexp.MustCompile(`<durationType>.*?</durationType>`)
	chord = re.ReplaceAllString(chord, "<durationType>"+dtype+"</durationType>")
	reDots := regexp.MustCompile(`(?s)\s*<dots>\d+</dots>`)
	chord = reDots.ReplaceAllString(chord, "")
	if dots > 0 {
		chord = strings.Replace(chord, "<durationType>",
			fmt.Sprintf("<dots>%d</dots>\n            <durationType>", dots), 1)
	}
	return chord
}

func stripArticulations(chord string) string {
	re := regexp.MustCompile(`(?s)\s*<Articulation>.*?</Articulation>`)
	return re.ReplaceAllString(chord, "")
}

func stripEids(chord string) string {
	re := regexp.MustCompile(`(?s)\s*<eid>[^<]*</eid>`)
	return re.ReplaceAllString(chord, "")
}

func stripTies(chord string) string {
	re := regexp.MustCompile(`(?s)\s*<Spanner type="Tie">.*?</Spanner>`)
	return re.ReplaceAllString(chord, "")
}

func rewriteTies(chord string, durTicks, prevDurTicks, division int, isCont, hasNext bool) string {
	chord = stripTies(chord)
	if !isCont && !hasNext {
		return chord
	}
	nextFrac := ticksToFrac(durTicks, division)
	prevFrac := "-" + ticksToFrac(prevDurTicks, division)
	reNote := regexp.MustCompile(`(?s)(<Note\b[^>]*>)`)
	return reNote.ReplaceAllStringFunc(chord, func(open string) string {
		var sp strings.Builder
		if hasNext {
			fmt.Fprintf(&sp, `
              <Spanner type="Tie">
                <Tie>
                  </Tie>
                <next>
                  <location>
                    <fractions>%s</fractions>
                    </location>
                  </next>
                </Spanner>`, nextFrac)
		}
		if isCont {
			fmt.Fprintf(&sp, `
              <Spanner type="Tie">
                <prev>
                  <location>
                    <fractions>%s</fractions>
                    </location>
                  </prev>
                </Spanner>`, prevFrac)
		}
		return open + sp.String()
	})
}

func ticksToFrac(ticks, division int) string {
	if ticks <= 0 {
		return "0"
	}
	whole := division * 4
	g := gcd(ticks, whole)
	return fmt.Sprintf("%d/%d", ticks/g, whole/g)
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}
