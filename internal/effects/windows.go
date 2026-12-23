// Package effects reconstructs buffs already active at pull, independent of
// the log provider, character build and simulator's ability to model them.
package effects

import (
	"cmp"
	"slices"
	"time"
)

type Durations interface {
	Duration(spell int32) time.Duration
}

type Kind int

const (
	Gain Kind = iota
	Fade
	Death
)

// Events are for one recipient. All times are relative to the pull.
type Event struct {
	Spell  int32
	Source string
	At     time.Duration
	Kind   Kind
}

type Window struct {
	Name       string
	Spell      int32
	Start, End time.Duration
	Estimated  bool
}

// AtPull consumes chronological observations. A refresh resets the timer.
// A fade without a gain is only an estimate, even if its timing is plausible.
func AtPull(events []Event, durations Durations) []Window {
	type key struct {
		spell  int32
		source string
	}
	active := map[key]Window{}
	seen := map[key]bool{}
	var deaths []time.Duration
	for _, e := range events {
		if e.Kind == Death {
			deaths = append(deaths, e.At)
			continue
		}
		d := durations.Duration(e.Spell)
		if d <= 0 || e.At <= -d {
			continue
		}
		k := key{e.Spell, e.Source}
		if e.At < 0 {
			if e.Kind == Gain {
				active[k] = Window{Spell: e.Spell, Start: e.At, End: e.At + d}
			} else {
				delete(active, k)
			}
			seen[k] = true
			continue
		}
		if e.Kind == Fade {
			if w, ok := active[k]; ok {
				w.End = min(w.End, e.At)
				active[k] = w
			} else if !seen[k] && e.At > 0 && e.At < d {
				active[k] = Window{Spell: e.Spell, Start: e.At - d, End: e.At, Estimated: true}
			}
		}
		seen[k] = true
	}
	var out []Window
	for _, w := range active {
		for _, death := range deaths {
			if death < w.Start {
				continue
			}
			// A death can appear slightly after the aura removals it caused.
			if death <= 0 || (w.Estimated && death <= w.End+time.Second) {
				w.End = 0
				break
			}
			w.End = min(w.End, death)
		}
		if w.End > 0 {
			out = append(out, w)
		}
	}
	slices.SortFunc(out, func(a, b Window) int {
		if a.Estimated != b.Estimated {
			if a.Estimated {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.Spell, b.Spell), cmp.Compare(b.End, a.End), cmp.Compare(b.Start, a.Start))
	})
	return out
}
