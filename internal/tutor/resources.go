package tutor

import (
	"math"
	"slices"
	"sort"
)

// ComboSource describes a triggered gain. A refund after a finisher is
// independent of the points spent and has no parent builder.
type ComboSource struct {
	Builders  []string
	OnBuilder bool
	Random    bool
}

func (timeline *RotationTimeline) annotateResources(sources map[int32]ComboSource) {
	annotateCasts(timeline.Sim.Casts, timeline.Sim.Events, sources, false)
	annotateCasts(timeline.Raid.Casts, timeline.Raid.Events, sources, true)
	if replay := timeline.Replay; replay != nil {
		if replay.Mismatch {
			replay.Events = replayGains(replay.Casts, replay.Events, sources)
		}
		for i := range replay.Alternatives {
			track := &replay.Alternatives[i].Track
			track.Events = replayGains(track.Casts, track.Events, sources)
		}
	}
}

// Only the raid and benchmark feed Hits & procs. Replay lanes need the
// full trace for combo-point attribution, then only independent gains.
func replayGains(casts []TimelineCast, events []TraceEvent, sources map[int32]ComboSource) []TraceEvent {
	annotateCasts(casts, events, sources, false)
	return slices.DeleteFunc(events, func(e TraceEvent) bool { return !e.Bonus })
}

// Gains can precede the WCL cast by a few milliseconds. Match the closest
// eligible source, never just the first action sharing a timestamp.
func gainCast(casts []TimelineCast, gain TraceEvent, eligible func(TimelineCast) bool) int {
	const window = .15
	first := sort.Search(len(casts), func(i int) bool { return casts[i].At >= gain.At-window })
	best := -1
	for i := first; i < len(casts) && casts[i].At <= gain.At+window; i++ {
		if eligible(casts[i]) && (best < 0 || math.Abs(casts[i].At-gain.At) < math.Abs(casts[best].At-gain.At)) {
			best = i
		}
	}
	return best
}

func finisher(c TimelineCast) bool {
	switch c.Name {
	case "Death Mark", "Rupture", "Eviscerate", "Expose Armor", "Slice and Dice", "Kidney Shot", "Envenom", "Rip", "Ferocious Bite", "Savage Roar":
		return true
	}
	return false
}

func annotateCasts(casts []TimelineCast, events []TraceEvent, sources map[int32]ComboSource, inferSpend bool) {
	// Keep direct gains separate from triggers until all builders are known.
	// Initiative can be logged before Garrote's own point.
	var triggers []*TraceEvent
	for i := range events {
		e := &events[i]
		if e.At < 0 || e.Amount <= 0 {
			continue
		}
		switch e.Result {
		case "Energy", "Mana", "Rage", "CP":
		default:
			continue
		}
		parent := gainCast(casts, *e, func(c TimelineCast) bool { return c.Entity == e.Entity && e.Entity != (Entity{}) })
		if e.Result != "CP" {
			e.Bonus = parent < 0
			continue
		}
		if parent >= 0 && !finisher(casts[parent]) {
			casts[parent].Added += int(e.Amount)
		} else {
			triggers = append(triggers, e)
		}
	}
	var independent []*TraceEvent
	for _, e := range triggers {
		rule := sources[e.Entity.SpellID]
		e.Bonus = rule.Random
		parent := gainCast(casts, *e, func(c TimelineCast) bool {
			return slices.Contains(rule.Builders, c.Name) || rule.OnBuilder && c.Added > 0
		})
		if parent >= 0 {
			casts[parent].Added += int(e.Amount)
		} else {
			independent = append(independent, e)
		}
	}
	// WoWSims supplies pre-cast balances. WCL often supplies them only
	// for finishers, so carry effective gains until the next observed balance.
	sort.SliceStable(independent, func(i, j int) bool { return independent[i].At < independent[j].At })
	points, limit := 0, 5
	target := ""
	for i := range casts {
		c := &casts[i]
		if c.Added == 0 && c.Spent == 0 && !(inferSpend && finisher(*c)) {
			continue
		}
		if c.target != "" && c.Name != "Slice and Dice" {
			if target != "" && target != c.target {
				points = 0
			}
			target = c.target
		}
		for len(independent) > 0 && independent[0].At < c.At {
			points = min(limit, points+int(independent[0].Amount))
			independent = independent[1:]
		}
		if c.MaxPoints > 0 {
			points, limit = c.Points, c.MaxPoints
		}
		if c.Spent > 0 || finisher(*c) {
			if inferSpend {
				c.Spent = points
			}
			points = 0
		} else {
			c.Added = min(c.Added, max(0, limit-points))
			points += c.Added
			c.Points = points
		}
		c.MaxPoints = limit
	}
}
