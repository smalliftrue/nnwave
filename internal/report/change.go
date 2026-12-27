package report

import "fmt"

// Change is one discrete modification for user-facing logs.
type Change struct {
	Command string
	Part    string
	Measure int // 1-based; 0 if not measure-scoped
	Detail  string
}

func (c Change) String() string {
	loc := c.Part
	if c.Measure > 0 {
		if loc != "" {
			loc = fmt.Sprintf("%s measure %d", loc, c.Measure)
		} else {
			loc = fmt.Sprintf("measure %d", c.Measure)
		}
	}
	if loc == "" {
		return fmt.Sprintf("[%s] %s", c.Command, c.Detail)
	}
	return fmt.Sprintf("[%s] %s: %s", c.Command, loc, c.Detail)
}

// PrintAll writes each change on its own line.
func PrintAll(changes []Change) {
	for _, c := range changes {
		fmt.Println(c.String())
	}
}
