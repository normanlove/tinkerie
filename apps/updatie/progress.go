package updatie

// Overall progress of a run, as one percentage the window shows as a bar.
// Each phase gets a share of the bar; the install phase fills its share as the
// updates finish. The bar can only move forward within a run.

import "fmt"

type span struct{ from, to float64 }

// share of the bar each phase of a drivers run gets
var driverSpans = map[string]map[string]span{
	"check": {"scanning": {0, 35}, "searching": {35, 100}},
	"fix": {"scanning": {0, 8}, "searching": {8, 25}, "restorepoint": {25, 30},
		"installing": {30, 90}, "verifying": {90, 100}},
}

// ... and of a system update run
var osSpans = map[string]map[string]span{
	"check":   {"checking": {0, 100}},
	"fix":     {"fixing": {0, 80}, "checking": {80, 100}},
	"install": {"installing": {0, 100}},
}

func at(sp span, within float64) int {
	if within < 0 {
		within = 0
	}
	if within > 1 {
		within = 1
	}
	return int(sp.from + (sp.to-sp.from)*within + 0.5)
}

// itemFraction is how far through a list of updates a run is: finished ones
// count in full, the one being downloaded or installed counts as half.
func itemFraction(total, finished, active int) float64 {
	if total == 0 {
		return 0
	}
	return (float64(finished) + 0.5*float64(active)) / float64(total)
}

func driverProgress(s State) (int, string) {
	if !s.Busy {
		if s.Phase == "done" {
			return 100, "Finished"
		}
		return 0, ""
	}
	sp, ok := driverSpans[s.Run][s.Phase]
	if !ok {
		return 0, "Working…"
	}
	total, finished, active, cur := 0, 0, 0, ""
	for _, u := range s.Updates {
		if !u.Selected || u.State == "" {
			continue
		}
		total++
		switch u.State {
		case "done", "failed", "skipped":
			finished++
		case "downloading", "installing":
			active++
			cur = u.Title
		}
	}
	switch s.Phase {
	case "scanning":
		return at(sp, 0.4), "Scanning devices…"
	case "searching":
		return at(sp, 0.4), "Asking Windows Update for drivers…"
	case "restorepoint":
		return at(sp, 0.4), "Making a restore point…"
	case "verifying":
		return at(sp, 0.4), "Checking again…"
	case "installing":
		n := finished + 1
		if n > total {
			n = total
		}
		label := fmt.Sprintf("Installing driver %d of %d", n, total)
		if cur != "" {
			label += ": " + cur
		}
		return at(sp, itemFraction(total, finished, active)), label
	}
	return at(sp, 0.4), "Working…"
}

func osProgress(s OSState) (int, string) {
	if !s.Busy {
		if s.Phase == "done" {
			return 100, "Finished"
		}
		return 0, ""
	}
	sp, ok := osSpans[s.Run][s.Phase]
	if !ok {
		return 0, "Working…"
	}
	switch s.Phase {
	case "checking":
		return at(sp, 0.5), "Checking the system and asking for updates…"
	case "fixing":
		total, handled := 0, 0
		for _, b := range s.Blockers {
			if b.Fixable {
				total++
				if b.Fixed || b.Message != "" {
					handled++
				}
			}
		}
		return at(sp, itemFraction(total, handled, 1)), fmt.Sprintf("Fixing setting %d of %d…", min(handled+1, max(total, 1)), max(total, 1))
	case "installing":
		total, finished, active, cur := 0, 0, 0, ""
		for _, u := range s.Updates {
			if !u.Selected || u.State == "" {
				continue
			}
			total++
			switch u.State {
			case "done", "failed", "skipped":
				finished++
			case "downloading", "installing":
				active++
				cur = u.Title
			}
		}
		label := fmt.Sprintf("Installing %d of %d", min(finished+1, max(total, 1)), max(total, 1))
		if cur != "" {
			label += ": " + cur
		}
		return at(sp, itemFraction(total, finished, active)), label
	}
	return at(sp, 0.5), "Working…"
}
