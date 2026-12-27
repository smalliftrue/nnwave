package expose

import (
	"strings"
	"testing"

	"nnwave/internal/score"
)

func TestSplitChordPreservesOutboundTie(t *testing.T) {
	// Dotted quarter (720) starting at tick 720 crosses beat 3 (960); tied into next bar.
	orig := `          <Chord>
            <dots>1</dots>
            <durationType>quarter</durationType>
            <Note>
              <Spanner type="Tie">
                <Tie>
                  </Tie>
                <next>
                  <location>
                    <fractions>3/8</fractions>
                    </location>
                  </next>
                </Spanner>
              <pitch>69</pitch>
              <tpc>17</tpc>
              </Note>
            </Chord>`
	ev := score.Event{Kind: "chord", Tick: 720, DurationTicks: 720}
	repl, last := splitChordXML(orig, ev, []int{960}, 480)
	if last != 480 {
		t.Fatalf("last piece dur=%d want 480", last)
	}
	if !strings.Contains(repl, `<fractions>1/4</fractions>`) {
		t.Fatalf("expected outbound next fraction rescaled to 1/4; got:\n%s", repl)
	}
	// Must keep a Tie+next on the final piece (cross-bar), not only internal split ties.
	if strings.Count(repl, `<Spanner type="Tie">`) < 2 {
		t.Fatalf("expected internal + outbound ties; got:\n%s", repl)
	}
	if !strings.Contains(repl, "<next>") {
		t.Fatalf("outbound next tie missing:\n%s", repl)
	}
}

func TestSplitChordPreservesInboundTie(t *testing.T) {
	orig := `          <Chord>
            <durationType>half</durationType>
            <Note>
              <Spanner type="Tie">
                <prev>
                  <location>
                    <fractions>-1/4</fractions>
                    </location>
                  </prev>
                </Spanner>
              <pitch>69</pitch>
              <tpc>17</tpc>
              </Note>
            </Chord>`
	ev := score.Event{Kind: "chord", Tick: 480, DurationTicks: 960}
	repl, _ := splitChordXML(orig, ev, []int{960}, 480)
	if !strings.Contains(repl, `<fractions>-1/4</fractions>`) {
		t.Fatalf("inbound prev fraction should be preserved; got:\n%s", repl)
	}
}

func TestSkipWindThirdBeat(t *testing.T) {
	div := 480
	// Length exemptions (tick unused when duration alone qualifies).
	if !score.SkipWindThirdBeat(0, div*2+1, div, 4, 4) {
		t.Fatal("longer than half in 4/4 should be skipped")
	}
	if !score.SkipWindThirdBeat(0, div*4, div, 2, 2) {
		t.Fatal("whole in cut time should be skipped")
	}
	if !score.SkipWindThirdBeat(0, div*3+1, div, 12, 8) {
		t.Fatal("longer than dotted half in 12/8 should be skipped")
	}

	// Half from beat 2→4 in 4/4: on-beat to on-beat, crosses beat 3 → exempt.
	if !score.SkipWindThirdBeat(div, div*2, div, 4, 4) {
		t.Fatal("on-beat half spanning beat 3 should be skipped")
	}
	// Exact half from beat 1→3 ends ON beat 3 (does not cross); still on-beat→on-beat.
	if !score.SkipWindThirdBeat(0, div*2, div, 4, 4) {
		t.Fatal("on-beat half should be skipped")
	}
	// Syncopated: off-beat start, ends on beat 3 — not exempt.
	if score.SkipWindThirdBeat(div/2, div+div/2, div, 4, 4) {
		t.Fatal("off-beat start should not be skipped")
	}
	// On-beat start, ends off-beat after crossing beat 3.
	if score.SkipWindThirdBeat(div, div+div/2, div, 4, 4) {
		t.Fatal("on-beat start ending off-beat should not be skipped")
	}
}

func TestSkipPercBeatExpose(t *testing.T) {
	div := 480
	// Half note beat 1→3: on-beat→on-beat.
	if !score.SkipPercBeatExpose(0, div*2, div, 4, 4) {
		t.Fatal("on-beat half should be exempt for perc")
	}
	// Off-beat start.
	if score.SkipPercBeatExpose(div/2, div, div, 4, 4) {
		t.Fatal("off-beat eighth-to-beat should not be exempt")
	}
}

func TestSplitRestXML(t *testing.T) {
	orig := `          <Rest>
            <durationType>half</durationType>
            </Rest>`
	ev := score.Event{Kind: "rest", Tick: 480, DurationTicks: 960}
	out := splitRestXML(orig, ev, []int{960}, 480)
	if !strings.Contains(out, "quarter") {
		t.Fatalf("expected split into quarters; got:\n%s", out)
	}
	if strings.Count(out, "<Rest>") < 2 {
		t.Fatalf("expected two rests; got:\n%s", out)
	}
}
