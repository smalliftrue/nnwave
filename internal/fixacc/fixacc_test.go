package fixacc

import (
	"strings"
	"testing"
)

func TestEnsureAccentsMarcatosAboveForcesTopAnchor(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "below subtype",
			in: `<Chord>
            <Articulation>
              <subtype>articAccentBelow</subtype>
              <anchor>1</anchor>
              </Articulation>
            <Note><pitch>38</pitch></Note>
            </Chord>`,
			want: "articAccentAbove",
		},
		{
			name: "above subtype missing anchor (AUTO would sit below up-stems)",
			in: `<Chord>
            <Articulation>
              <subtype>articAccentAbove</subtype>
              </Articulation>
            <StemDirection>up</StemDirection>
            <Note><pitch>38</pitch></Note>
            </Chord>`,
			want: "<anchor>0</anchor>",
		},
		{
			name: "above subtype with bottom anchor",
			in: `<Chord>
            <Articulation>
              <subtype>articAccentAbove</subtype>
              <anchor>1</anchor>
              </Articulation>
            <Note><pitch>38</pitch></Note>
            </Chord>`,
			want: "<anchor>0</anchor>",
		},
		{
			name: "down direction",
			in: `<Chord>
            <Articulation>
              <direction>down</direction>
              <subtype>articMarcatoAbove</subtype>
              <anchor>0</anchor>
              </Articulation>
            <Note><pitch>51</pitch></Note>
            </Chord>`,
			want: "<direction>up</direction>",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, msgs := ensureAccentsMarcatosAbove(tc.in)
			if len(msgs) == 0 {
				t.Fatalf("expected change messages, got none; out=%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("expected %q in output:\n%s", tc.want, out)
			}
			if strings.Contains(out, "articAccentBelow") || strings.Contains(out, "articMarcatoBelow") {
				t.Fatalf("below subtype remains:\n%s", out)
			}
			if strings.Contains(out, "<anchor>1</anchor>") || strings.Contains(out, "<anchor>2</anchor>") {
				t.Fatalf("non-TOP anchor remains:\n%s", out)
			}
		})
	}
}
