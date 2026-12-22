// Package coaches contains the built-in raid review algorithms.
package coaches

import (
	"cmp"
	"fmt"
	"slices"

	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/tutor"
)

type coach struct {
	profile tutor.Profile
	review  func(tutor.Review) []tutor.Finding
}

func (c coach) Profile() tutor.Profile                 { return c.profile }
func (c coach) Analyze(r tutor.Review) []tutor.Finding { return c.review(r) }

func DPS() tutor.Analyzer {
	return coach{tutor.Profile{ID: tutor.DefaultProfile, Label: "DPS impact"}, func(r tutor.Review) []tutor.Finding {
		findings := append(reviewAbilities(r, tutor.Rotation), reviewAbilities(r, tutor.Cooldown)...)
		if overlap := deathMarkTiming(r); overlap != nil {
			findings = append(findings, *overlap)
		}
		findings = append(findings, reviewExecution(r)...)
		slices.SortStableFunc(findings, func(a, b tutor.Finding) int { return cmp.Compare(b.DPS, a.DPS) })
		return findings
	}}
}

func Rotation() tutor.Analyzer {
	return coach{tutor.Profile{ID: "rotation", Label: "Finishers & bleeds"}, func(r tutor.Review) []tutor.Finding {
		findings := reviewAbilities(r, tutor.Rotation)
		if overlap := deathMarkTiming(r); overlap != nil {
			findings = append([]tutor.Finding{*overlap}, findings...)
		}
		return findings
	}}
}

func Cooldowns() tutor.Analyzer {
	return coach{tutor.Profile{ID: "cooldowns", Label: "Cooldowns & trinkets"}, func(r tutor.Review) []tutor.Finding {
		findings := reviewAbilities(r, tutor.Cooldown)
		slices.SortStableFunc(findings, func(a, b tutor.Finding) int { return cmp.Compare(b.DPS, a.DPS) })
		return findings
	}}
}

func Execution() tutor.Analyzer {
	return coach{tutor.Profile{ID: "execution", Label: "Melee uptime & survival"}, reviewExecution}
}

type abilityRule struct {
	spell    tutor.Spell
	category tutor.Category
	practice string
}

var abilityRules = []abilityRule{
	{tutor.DeathMark, tutor.Rotation, "Spend 4–5 combo points when the target can take the payout."},
	{tutor.Rupture, tutor.Rotation, "Refresh close to expiry. Aim for ticks during Death Mark."},
	{tutor.Garrote, tutor.Rotation, "Use your opener or Vanish when Garrote can finish ticking."},
	{tutor.Slice, tutor.Rotation, "Refresh near expiry when the benchmark rotation calls for it."},
	{tutor.BloodFury, tutor.Cooldown, "Plan the first use and reserve any later activation."},
	{tutor.Vanish, tutor.Cooldown, "Plan an offensive Vanish into Garrote or Ambush when mechanics allow."},
	{tutor.Prep, tutor.Cooldown, "Use Preparation after spending the cooldowns it can reset."},
}

func reviewAbilities(r tutor.Review, category tutor.Category) []tutor.Finding {
	var findings []tutor.Finding
	for _, rule := range abilityRules {
		if rule.category != category {
			continue
		}
		index := slices.IndexFunc(r.Actions, func(a tutor.Action) bool { return a.Name == rule.spell.Name })
		if index < 0 {
			continue
		}
		action := r.Actions[index]
		if action.SimCasts < 0.6 {
			continue
		}
		shortfall := max(0, 1-float64(len(action.Casts))/action.SimCasts)
		evidence := fmt.Sprintf("%d logged casts · %.1f sim", len(action.Casts), action.SimCasts)
		if actual, ok := ownAura(r.Auras, rule.spell); ok && action.Uptime > 0 {
			shortfall = max(shortfall, 1-actual.Seconds/action.Uptime)
			evidence += fmt.Sprintf(" · %.0f%% vs %.0f%% uptime", 100*actual.Coverage, 100*action.Uptime/r.Pull.Seconds)
		}
		if shortfall < 0.18 {
			if rule.spell.Name == tutor.BloodFury.Name && len(action.Casts) > 0 && action.Casts[0] >= 20 {
				findings = append(findings, tutor.Finding{
					Category: category, Entity: action.Entity, Title: "Delayed Blood Fury",
					Evidence: fmt.Sprintf("First use %.1fs · 120s cooldown", action.Casts[0]),
					Practice: "Move it earlier if the delay costs a use or misses an uptime window.", Times: action.Casts,
				})
			}
			continue
		}
		entry := tutor.Finding{
			Category: category, Entity: action.Entity, Title: rule.spell.Name + " shortfall",
			Evidence: evidence, Practice: rule.practice, Times: action.Casts,
		}
		if without, ok := r.Without[rule.spell.Name]; ok && r.Baseline.DPS > without {
			entry.DPS = shortfall * (r.Baseline.DPS - without)
			entry.Basis = "Sim DPS change with this ability disabled × observed usage shortfall. Estimates overlap."
		}
		findings = append(findings, entry)
	}
	if category == tutor.Cooldown {
		for _, action := range r.Actions {
			if action.Entity.ItemID == 0 || !action.Tracked || action.SimCasts < 0.8 || float64(len(action.Casts))+0.6 >= action.SimCasts {
				continue
			}
			findings = append(findings, tutor.Finding{
				Category: category, Entity: action.Entity, Title: action.Name + " shortfall",
				Evidence: fmt.Sprintf("%d casts or aura activations · %.1f sim", len(action.Casts), action.SimCasts),
				Practice: "Plan the on-use window and check the aura at activation.", Times: action.Casts,
			})
		}
	}
	return findings
}

func ownAura(auras []tutor.Aura, spell tutor.Spell) (tutor.Aura, bool) {
	for _, aura := range auras {
		if (aura.Side == "Your target debuff" || aura.Side == "Player buff") && spell.Matches(aura.ID, aura.Name) {
			return aura, true
		}
	}
	return tutor.Aura{}, false
}

func deathMarkTiming(r tutor.Review) *tutor.Finding {
	mark, ok := ownAura(r.Auras, tutor.DeathMark)
	if !ok {
		return nil
	}
	var empty []float64
	windows := 0
	for _, window := range mark.Windows {
		if window.End-window.Start < 3 {
			continue
		}
		windows++
		tick := slices.ContainsFunc(r.Pull.Events, func(e combatlog.Event) bool {
			at := e.At.Seconds()
			return e.Source == r.Pull.Player.GUID && e.Target == r.Target.GUID && at >= window.Start && at <= window.End &&
				e.Kind == "SPELL_PERIODIC_DAMAGE" && (tutor.Rupture.Matches(e.ID, e.Name) || tutor.Garrote.Matches(e.ID, e.Name))
		})
		if !tick {
			empty = append(empty, window.Start)
		}
	}
	if len(empty) == 0 {
		return nil
	}
	return &tutor.Finding{
		Category: tutor.Rotation, Entity: tutor.Entity{SpellID: mark.ID}, Title: "Death Mark without bleed ticks",
		Evidence: fmt.Sprintf("%d of %d tracked windows had no Garrote or Rupture ticks", len(empty), windows),
		Practice: "Line up a bleed when you can keep Death Mark on schedule.", Times: empty,
	}
}

func reviewExecution(r tutor.Review) []tutor.Finding {
	var findings []tutor.Finding
	previous, longest, gapStart := 0.0, 0.0, 0.0
	swings, parries, samples, capped := 0, 0, 0, 0
	death := -1.0
	for _, e := range r.Pull.Events {
		at := e.At.Seconds()
		if at < 0 || at > r.Pull.Seconds {
			continue
		}
		if e.Kind == "UNIT_DIED" && e.Target == r.Pull.Player.GUID && death < 0 {
			death = at
		}
		if e.Source != r.Pull.Player.GUID {
			continue
		}
		if e.InfoGUID == r.Pull.Player.GUID && e.MaxEnergy >= 80 && e.MaxEnergy <= 200 {
			samples++
			if e.Energy >= e.MaxEnergy {
				capped++
			}
		}
		if e.Target != r.Target.GUID || (e.Kind != "SWING_DAMAGE" && e.Kind != "SWING_MISSED") {
			continue
		}
		if swings > 0 && at-previous > longest {
			longest, gapStart = at-previous, previous
		}
		previous = at
		swings++
		if e.Miss == "PARRY" {
			parries++
		}
	}
	if death >= 0 && r.Pull.Seconds-death >= 3 {
		findings = append(findings, tutor.Finding{Category: tutor.Execution, Title: "Death",
			Evidence: fmt.Sprintf("Died %.1fs before encounter end", r.Pull.Seconds-death),
			Practice: "Review incoming damage and defensive cooldowns around the death.", Times: []float64{death}})
	}
	if longest >= 5 && swings >= 3 {
		findings = append(findings, tutor.Finding{Category: tutor.Execution, Title: "Melee downtime",
			Evidence: fmt.Sprintf("%.1fs between swings on the selected target", longest),
			Practice: "Check boss mechanics, target swaps, and auto-attack.", Times: []float64{gapStart, gapStart + longest}})
	}
	if parries >= 2 {
		findings = append(findings, tutor.Finding{Category: tutor.Execution, Title: "Parried swings",
			Evidence: fmt.Sprintf("%d of %d swings parried", parries, swings),
			Practice: "Attack from behind when boss mechanics allow."})
	}
	if capped >= 3 && float64(capped)/float64(samples) >= 0.1 {
		findings = append(findings, tutor.Finding{Category: tutor.Execution, Title: "Energy cap",
			Evidence: fmt.Sprintf("%d of %d energy snapshots at cap", capped, samples),
			Practice: "Spend energy earlier when in melee range and outside planned pooling."})
	}
	return findings
}
