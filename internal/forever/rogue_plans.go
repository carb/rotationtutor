package forever

import (
	"cmp"
	"math"
	"slices"

	"rotationtutor/internal/tutor"

	"github.com/wowsims/forever/sim/core/spelldata"
)

// Propose changes from observed aura gaps. The simulator still decides
// whether an attempt is legal and whether the complete plan improves DPS.
func roguePlans(casts []tutor.TimelineCast, input tutor.Input, benchmark tutor.Comparison) [][]tutor.TimelineCast {
	var fury, garrotes []tutor.TimelineCast
	var openings, bleeds, ruptures []tutor.Window
	for _, a := range input.Auras {
		switch {
		case a.Side == "Player buff" && a.ID == 1329326:
			openings = a.Windows
		case a.Side == "Your target debuff" && tutor.Garrote.Matches(a.ID, a.Name):
			bleeds = a.Windows
		case a.Side == "Your target debuff" && tutor.Rupture.Matches(a.ID, a.Name):
			ruptures = a.Windows
		}
	}
	var garrote, rupture tutor.TimelineCast
	for _, c := range benchmark.FirstIteration.Casts {
		switch c.Name {
		case tutor.BloodFury.Name:
			if len(input.Actual[c.Name].Casts) == 0 && c.At < input.ActiveUntil {
				if len(fury) > 0 {
					c.At = fury[len(fury)-1].At + 120
				}
				fury = append(fury, c)
			}
		case tutor.Garrote.Name:
			garrote = c
		case tutor.Rupture.Name:
			rupture = c
		}
	}
	duration := 0.0
	if data := spelldata.Find(garrote.Entity.SpellID); data != nil {
		duration = data.Duration().Seconds()
	}
	// Talents can extend the base bleed. Merged coverage windows can
	// include several refreshes, so measure from the last recorded cast.
	for _, window := range bleeds {
		if window.End >= input.ActiveUntil {
			continue
		}
		last := window.Start
		for _, at := range input.Actual[tutor.Garrote.Name].Casts {
			if at >= last && at < window.End {
				last = at
			}
		}
		duration = max(duration, window.End-last)
	}
	nextRefresh := 0.0
	for _, window := range openings {
		if slices.ContainsFunc(input.Actual[tutor.Garrote.Name].Casts, func(at float64) bool { return at >= window.Start && at <= window.End }) {
			continue
		}
		at := max(window.Start+1, nextRefresh)
		for _, bleed := range bleeds {
			if bleed.Start <= at && bleed.End > at {
				at = bleed.End
			}
		}
		for _, c := range casts {
			if math.Abs(c.At-at) < 0.99 {
				at = c.At + 1
			}
		}
		if garrote.Name != "" && at < min(window.End, input.ActiveUntil) {
			garrote.At = at
			garrotes = append(garrotes, garrote)
			nextRefresh = at + duration
		}
	}
	finishers := slices.Clone(casts)
	var marks []tutor.TimelineCast
	previous := -10.0
	for i, c := range casts {
		if c.Name != tutor.DeathMark.Name {
			continue
		}
		expired := slices.ContainsFunc(ruptures, func(w tutor.Window) bool { return c.At >= w.End && c.At-w.End < 2 })
		if expired && rupture.Name != "" && c.At < input.ActiveUntil {
			rupture.At = c.At
			finishers[i] = rupture
			// Recover a delayed mark in an open GCD before the refresh.
			for at := max(previous+10, c.At-5); at <= c.At-1; at += 0.1 {
				if !slices.ContainsFunc(casts, func(old tutor.TimelineCast) bool { return math.Abs(at-old.At) < 0.99 }) {
					c.At = math.Round(at*100) / 100
					marks = append(marks, c)
					break
				}
			}
		}
		previous = c.At
	}
	var plans [][]tutor.TimelineCast
	for mask := 1; mask < 8; mask++ {
		plan := slices.Clone(casts)
		if mask&1 != 0 {
			plan = slices.Concat(finishers, marks)
		}
		if mask&2 != 0 {
			plan = append(plan, garrotes...)
		}
		if mask&4 != 0 {
			plan = slices.Concat(fury, plan)
		}
		slices.SortStableFunc(plan, func(a, b tutor.TimelineCast) int { return cmp.Compare(a.At, b.At) })
		if !slices.Equal(plan, casts) && !slices.ContainsFunc(plans, func(other []tutor.TimelineCast) bool { return slices.Equal(plan, other) }) {
			plans = append(plans, plan)
		}
	}
	return plans
}
