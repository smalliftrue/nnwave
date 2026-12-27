package comply

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"nnwave/internal/report"
	"nnwave/internal/score"
	"nnwave/internal/template"
)

// Apply updates instrument ranges and drumline mappings/noteheads to match the template.
// scope selects percussion (-p), non-percussion (-np), or both (default).
// Glockenspiel is non-percussion.
func Apply(s *score.Score, scope score.PartScope) ([]report.Change, error) {
	var changes []report.Change
	raw := string(s.Raw)

	doNonPerc := scope == score.ScopeAll || scope == score.ScopeNonPercOnly
	doPerc := scope == score.ScopeAll || scope == score.ScopePercOnly

	if doNonPerc {
		for attr, r := range template.Ranges {
			re := regexp.MustCompile(`(?s)(<Instrument id="` + regexp.QuoteMeta(attr) + `">)(.*?)(</Instrument>)`)
			raw = re.ReplaceAllStringFunc(raw, func(block string) string {
				m := re.FindStringSubmatch(block)
				if len(m) < 4 {
					return block
				}
				body := m[2]
				orig := body
				name := firstTag(body, "longName")
				if name == "" {
					name = firstTag(body, "trackName")
				}
				if name == "" {
					name = attr
				}
				body = setTag(body, "minPitchP", strconv.Itoa(r.MinP))
				body = setTag(body, "maxPitchP", strconv.Itoa(r.MaxP))
				body = setTag(body, "minPitchA", strconv.Itoa(r.MinA))
				body = setTag(body, "maxPitchA", strconv.Itoa(r.MaxA))
				if body != orig {
					changes = append(changes, report.Change{
						Command: "comply",
						Part:    name,
						Detail: fmt.Sprintf("set ranges P[%d–%d] A[%d–%d]",
							r.MinP, r.MaxP, r.MinA, r.MaxA),
					})
				}
				return m[1] + body + m[3]
			})
		}
	}

	if doPerc {
		for _, attr := range []string{
			"marching-snare", "marching-tenor-drums", "marching-bass-drums", "marching-cymbals",
		} {
			frag, ok := template.DrumXML(attr)
			if !ok {
				continue
			}
			re := regexp.MustCompile(`(?s)(<Instrument id="` + regexp.QuoteMeta(attr) + `">)(.*?)(</Instrument>)`)
			raw = re.ReplaceAllStringFunc(raw, func(block string) string {
				m := re.FindStringSubmatch(block)
				if len(m) < 4 {
					return block
				}
				body := m[2]
				name := firstTag(body, "longName")
				if name == "" {
					name = attr
				}
				newBody, n := replaceDrumset(body, frag)
				if n > 0 {
					changes = append(changes, report.Change{
						Command: "comply",
						Part:    name,
						Detail:  "replaced drumset MIDI mappings and noteheads from template",
					})
				}
				return m[1] + newBody + m[3]
			})
		}
	}

	s.Raw = []byte(raw)
	return changes, nil
}

func firstTag(s, tag string) string {
	re := regexp.MustCompile(`(?s)<` + tag + `>(.*?)</` + tag + `>`)
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func setTag(body, tag, val string) string {
	re := regexp.MustCompile(`<` + tag + `>.*?</` + tag + `>`)
	repl := "<" + tag + ">" + val + "</" + tag + ">"
	if re.MatchString(body) {
		return re.ReplaceAllString(body, repl)
	}
	reTN := regexp.MustCompile(`(?s)(<trackName>.*?</trackName>)`)
	if reTN.MatchString(body) {
		return reTN.ReplaceAllString(body, "${1}\n        "+repl)
	}
	return body + "\n        " + repl
}

func replaceDrumset(body, frag string) (string, int) {
	changes := 0
	reDrum := regexp.MustCompile(`(?s)\s*<Drum\s+pitch="\d+">.*?</Drum>`)
	cleaned := reDrum.ReplaceAllString(body, "")
	if cleaned != body {
		changes++
	}
	if cols := regexp.MustCompile(`<percussionPanelColumns>\d+</percussionPanelColumns>`).FindString(frag); cols != "" {
		reCols := regexp.MustCompile(`<percussionPanelColumns>\d+</percussionPanelColumns>`)
		if reCols.MatchString(cleaned) {
			cleaned = reCols.ReplaceAllString(cleaned, cols)
		} else if strings.Contains(cleaned, "<useDrumset>1</useDrumset>") {
			cleaned = strings.Replace(cleaned, "<useDrumset>1</useDrumset>", "<useDrumset>1</useDrumset>\n        "+cols, 1)
		}
	}
	drumsOnly := regexp.MustCompile(`(?s)(<Drum\s+pitch="\d+">.*?</Drum>)`).FindAllString(frag, -1)
	insert := "\n"
	for _, d := range drumsOnly {
		insert += "        " + strings.TrimSpace(d) + "\n"
	}
	anchors := []string{"<clef>", "<singleNoteDynamics>", "<Channel>", "</Instrument>"}
	placed := false
	for _, a := range anchors {
		if i := strings.Index(cleaned, a); i >= 0 {
			cleaned = cleaned[:i] + insert + cleaned[i:]
			placed = true
			changes++
			break
		}
	}
	if !placed {
		cleaned += insert
		changes++
	}
	return cleaned, changes
}
