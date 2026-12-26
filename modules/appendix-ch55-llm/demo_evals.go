package main

import (
	"context"
	"fmt"
)

// missedByGrader is the one overstated claim the scripted grader lets
// through, in both prompt versions.
var missedByGrader = labelled()[9].DisputeID + "-" + string(Delivered)

func evalVersion(version string) ([]Score, Nano, error) {
	examples := labelled()
	in := NewStandIn(scriptFor(examples, version, missedByGrader))
	defer in.Close()
	s := NewService(in.URL, in.Now)
	scores, err := s.runEval(context.Background(), examples)
	var spent Nano
	for _, n := range s.Budget.used {
		spent += n
	}
	return scores, spent, err
}

func demoEval() error {
	v1, spent, err := evalVersion("v1")
	if err != nil {
		return err
	}
	type row struct{ planted, code, labels, grader, nobody int }
	rows := map[Fault]*row{}
	for i, s := range v1 {
		f, bad := planted["v1"][i]
		if !bad {
			if !s.Pass() {
				return fmt.Errorf("example %d is right but was marked wrong", i)
			}
			continue
		}
		r := rows[f]
		if r == nil {
			r = &row{}
			rows[f] = r
		}
		r.planted++
		if len(s.Code) > 0 {
			r.code++
		}
		if s.Labels {
			r.labels++
		}
		if s.Grader {
			r.grader++
		}
		if s.Pass() {
			r.nobody++
		}
	}
	fmt.Printf("%-40s %7s %5s %7s %7s %7s\n", "fault planted in prompt v1's answers", "planted", "code", "labels", "grader", "nobody")
	var t row
	for _, f := range []Fault{Invented, WrongDoc, UnknownDoc, Dropped, Cropped, Overstated} {
		r := rows[f]
		fmt.Printf("%-40s %7d %5d %7d %7d %7d\n", f, r.planted, r.code, r.labels, r.grader, r.nobody)
		t.planted += r.planted
		t.code += r.code
		t.labels += r.labels
		t.grader += r.grader
		t.nobody += r.nobody
	}
	fmt.Printf("%-40s %7d %5d %7d %7d %7d\n", "all", t.planted, t.code, t.labels, t.grader, t.nobody)
	fmt.Printf("\n40 answers, %v by the stand-in's token count\n", spent)
	return nil
}

func demoCompare() error {
	v1, _, err := evalVersion("v1")
	if err != nil {
		return err
	}
	v2, _, err := evalVersion("v2")
	if err != nil {
		return err
	}
	pass := func(scores []Score) (n int) {
		for _, s := range scores {
			if s.Pass() {
				n++
			}
		}
		return n
	}
	a, b := pass(v1), pass(v2)
	fixed, broke := 0, 0
	for i := range v1 {
		switch {
		case !v1[i].Pass() && v2[i].Pass():
			fixed++
		case v1[i].Pass() && !v2[i].Pass():
			broke++
		}
	}
	line := func(name string, k, n int) {
		low, high := wilson(k, n)
		fmt.Printf("%-10s %3d of %3d = %.1f%%   95%% interval %.1f%% to %.1f%%\n", name, k, n, 100*float64(k)/float64(n), 100*low, 100*high)
	}
	line("prompt v1", a, 40)
	line("prompt v2", b, 40)
	low, high := difference(a, 40, b, 40)
	fmt.Printf("v2 - v1    %+.1f points          95%% interval %+.1f to %+.1f points\n\n", 100*float64(b-a)/40, 100*low, 100*high)

	fmt.Println("the same two pass rates, with more examples in each group")
	for _, times := range []int{1, 2, 3, 4, 10} {
		low, high := difference(a*times, 40*times, b*times, 40*times)
		verdict := "could be luck"
		if low > 0 {
			verdict = "a real difference is likely"
		}
		fmt.Printf("%5d examples   %+5.1f to %+5.1f points   %s\n", 40*times, 100*low, 100*high, verdict)
	}
	fmt.Printf("\nflips on the same 40 examples: v2 fixed %d and broke %d; luck alone does this %.0f%% of the time\n", fixed, broke, 100*signTest(fixed, broke))
	return nil
}

// demoGrade compares the scripted grader with people's verdicts on 60
// pairs, then does the same for a grader that approves everything.
func demoGrade() error {
	ps, people := pairs(labelled())
	wrong := map[string]bool{"J-07": true, "J-31": true, "J-46": true, "J-49": true, "J-52": true, "J-55": true, "J-58": true}
	verdict := map[string]bool{}
	for i, p := range ps {
		verdict[p.ID] = people[i] != wrong[p.ID]
	}
	in := NewStandIn(func(c Call) Reply {
		if verdict[c.Subject] {
			return Reply{Text: `{"verdict":"supported"}`}
		}
		return Reply{Text: `{"verdict":"unsupported"}`}
	})
	defer in.Close()
	s := NewService(in.URL, in.Now)

	report := func(name string, judge func(Pair) (bool, error)) error {
		var yy, yn, ny, nn int
		for i, p := range ps {
			ok, err := judge(p)
			if err != nil {
				return err
			}
			switch {
			case people[i] && ok:
				yy++
			case people[i]:
				yn++
			case ok:
				ny++
			default:
				nn++
			}
		}
		agree, k := kappa(yy, yn, ny, nn)
		fmt.Printf("%s\n", name)
		fmt.Printf("  people say supported:    grader agrees on %2d of %d\n", yy, yy+yn)
		fmt.Printf("  people say unsupported:  grader agrees on %2d of %d\n", nn, ny+nn)
		fmt.Printf("  agreement %.1f%%, kappa %.2f\n\n", 100*agree, k)
		return nil
	}
	if err := report("scripted grader", func(p Pair) (bool, error) { return s.supported(context.Background(), p) }); err != nil {
		return err
	}
	return report("a grader that approves everything", func(Pair) (bool, error) { return true, nil })
}
