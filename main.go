package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nnwave/internal/check"
	"nnwave/internal/comply"
	"nnwave/internal/expose"
	"nnwave/internal/fixacc"
	"nnwave/internal/mscz"
	"nnwave/internal/report"
	"nnwave/internal/score"
)

type modifyFn func(*score.Score, score.PartScope) ([]report.Change, error)

type modifyStep struct {
	name  string
	scope score.PartScope
	fn    modifyFn
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "check":
		err = cmdCheck(args)
	case "comply", "expose", "fixacc":
		err = cmdModify(append([]string{cmd}, args...))
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "nnwave: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `nnwave — marching-band MuseScore (.mscz) checker and fixer

Usage:
  nnwave check [-minor|-reg|-major] file.mscz
  nnwave [comply|expose|fixacc] [-np|-p] ... file.mscz output.mscz

Scope flags (per modify command; default = both):
  -np        non-percussion only (includes glockenspiel)
  -p         percussion only (excludes glockenspiel)

Multiple modify commands may be chained in one run, each with its own scope:
  nnwave expose -np fixacc in.mscz out.mscz
  nnwave comply expose -p fixacc -np in.mscz out.mscz

check prints warnings at or above the given severity (default -reg).
Modification commands extract to a timestamp folder, edit the .mscx, print
each change, then repack. Overwriting the same path asks for confirmation.
`)
}

func cmdCheck(args []string) error {
	min := score.Reg
	var file string
	for _, a := range args {
		switch strings.TrimPrefix(a, "-") {
		case "minor", "reg", "major":
			if sev, ok := score.ParseSeverityFlag(strings.TrimPrefix(a, "-")); ok {
				min = sev
			}
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag %s (want -minor, -reg, or -major)", a)
			}
			file = a
		}
	}
	if file == "" {
		return fmt.Errorf("check requires a .mscz file")
	}
	return mscz.WithExtract(file, func(_, mscxPath string) error {
		s, err := score.Load(mscxPath)
		if err != nil {
			return err
		}
		warns := check.Run(s, min)
		if len(warns) == 0 {
			fmt.Println("No warnings at or above", min.String())
			return nil
		}
		current := ""
		for _, w := range warns {
			if w.PartName != current {
				current = w.PartName
				fmt.Printf("\n== %s ==\n", current)
			}
			fmt.Println(score.FormatWarning(w))
		}
		fmt.Printf("\n%d warning(s)\n", len(warns))
		return nil
	})
}

func parseModifySteps(args []string) (steps []modifyStep, paths []string, err error) {
	i := 0
	for i < len(args) {
		name := args[i]
		fn, ok := modifyFunc(name)
		if !ok {
			break
		}
		i++
		scope := score.ScopeAll
		if i < len(args) {
			if sc, ok := score.ParsePartScopeFlag(args[i]); ok {
				scope = sc
				i++
			}
		}
		steps = append(steps, modifyStep{name: name, scope: scope, fn: fn})
	}
	paths = args[i:]
	if len(steps) == 0 {
		return nil, nil, fmt.Errorf("expected modify command (comply, expose, fixacc)")
	}
	if len(paths) != 2 {
		return nil, nil, fmt.Errorf("requires: [comply|expose|fixacc] [-np|-p] ... file.mscz output.mscz")
	}
	for _, p := range paths {
		if strings.HasPrefix(p, "-") {
			return nil, nil, fmt.Errorf("unexpected flag %s after modify commands", p)
		}
	}
	return steps, paths, nil
}

func modifyFunc(name string) (modifyFn, bool) {
	switch name {
	case "comply":
		return comply.Apply, true
	case "expose":
		return expose.Apply, true
	case "fixacc":
		return fixacc.Apply, true
	default:
		return nil, false
	}
}

func cmdModify(args []string) error {
	steps, paths, err := parseModifySteps(args)
	if err != nil {
		return err
	}
	inPath, outPath := paths[0], paths[1]
	if !strings.EqualFold(filepath.Ext(inPath), ".mscz") {
		return fmt.Errorf("input must be .mscz")
	}

	inAbs, err := filepath.Abs(inPath)
	if err != nil {
		return err
	}
	outAbs, err := filepath.Abs(outPath)
	if err != nil {
		return err
	}
	if inAbs == outAbs {
		ok, err := confirm(fmt.Sprintf("Overwrite %s in place? [y/N] ", outPath))
		if err != nil {
			return err
		}
		if !ok {
			fmt.Println("Aborted; no changes written.")
			return nil
		}
	}

	return mscz.ModifyExtract(inPath, outPath, func(workDir, mscxPath string) error {
		for _, step := range steps {
			s, err := score.Load(mscxPath)
			if err != nil {
				return err
			}
			changes, err := step.fn(s, step.scope)
			if err != nil {
				return err
			}
			fmt.Printf("\n== %s changes (%d) [%s] ==\n", step.name, len(changes), step.scope)
			if len(changes) == 0 {
				fmt.Println("(no changes)")
			} else {
				report.PrintAll(changes)
			}
			if err := s.WriteRaw(mscxPath); err != nil {
				return err
			}
			if step.name == "fixacc" && (step.scope == score.ScopeAll || step.scope == score.ScopePercOnly) {
				if n, err := fixacc.PatchPercussionExcerpts(workDir); err != nil {
					return err
				} else if n > 0 {
					fmt.Printf("[fixacc] synced articulations in %d percussion excerpt(s)\n", n)
				}
			}
		}
		fmt.Printf("\nWrote %s\n", outPath)
		return nil
	})
}

func confirm(prompt string) (bool, error) {
	fmt.Fprint(os.Stderr, prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return false, err
	}
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "y" || line == "yes", nil
}
