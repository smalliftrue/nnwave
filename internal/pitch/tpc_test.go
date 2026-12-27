package pitch

import "testing"

func TestNameFromTPC(t *testing.T) {
	cases := map[int]string{
		14: "C", 21: "C#", 7: "Cb", 28: "C##", 0: "Cbb",
		19: "B", 26: "B#", 12: "Bb", 33: "B##",
		13: "F", 6: "Fb", 20: "F#",
	}
	for tpc, want := range cases {
		if got := NameFromTPC(tpc); got != want {
			t.Errorf("NameFromTPC(%d)=%q want %q", tpc, got, want)
		}
	}
}

func TestSimplify(t *testing.T) {
	n, ch := SimplifyAccidental(83, 7) // Cb -> B
	if !ch || NameFromTPC(n) != "B" {
		t.Fatalf("Cb simplify: tpc=%d name=%s ch=%v", n, NameFromTPC(n), ch)
	}
	n, ch = SimplifyAccidental(85, 21) // C# stays C# (no auto flat)
	if ch {
		t.Fatalf("C# should not auto-convert to flat, got %s", NameFromTPC(n))
	}
	n, ch = SimplifyAccidental(49, 33) // B## -> C#
	if !ch || NameFromTPC(n) != "C#" {
		t.Fatalf("B##: tpc=%d name=%s ch=%v", n, NameFromTPC(n), ch)
	}
	n, ch = SimplifyAccidental(65, 25) // E# -> F
	if !ch || NameFromTPC(n) != "F" {
		t.Fatalf("E#: tpc=%d name=%s ch=%v", n, NameFromTPC(n), ch)
	}
}
