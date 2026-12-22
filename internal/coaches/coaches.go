// Package coaches contains the built-in raid review algorithms.
package coaches

import (
	"cmp"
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
}

var abilityRules = []abilityRule{
	{tutor.DeathMark, tutor.Rotation},
	{tutor.Rupture, tutor.Rotation},
	{tutor.Garrote, tutor.Rotation},
	{tutor.Slice, tutor.Rotation},
	{tutor.BloodFury, tutor.Cooldown},
	{tutor.Vanish, tutor.Cooldown},
	{tutor.Prep, tutor.Cooldown},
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
		metrics := []tutor.FindingMetric{{
			Label: "Casts", Value: float64(len(action.Casts)), Reference: &action.SimCasts, ReferenceLabel: "sim",
		}}
		if actual, ok := ownAura(r.Auras, rule.spell); ok && action.Uptime > 0 {
			shortfall = max(shortfall, 1-actual.Seconds/action.Uptime)
			simUptime := 100 * action.Uptime / r.Pull.Seconds
			metrics = append(metrics, tutor.FindingMetric{
				Label: "Uptime", Value: 100 * actual.Coverage, Reference: &simUptime, ReferenceLabel: "sim", Unit: "%",
			})
		}
		if shortfall < 0.18 {
			if rule.spell.Name == tutor.BloodFury.Name && len(action.Casts) > 0 && action.Casts[0] >= 20 {
				findings = append(findings, tutor.Finding{
					Category: category, Entity: action.Entity, Title: "Delayed Blood Fury", Focus: "Cooldown timing", IssueAt: action.Casts[:1],
					Metrics: []tutor.FindingMetric{
						{Label: "First use", Value: action.Casts[0], Unit: "s"},
						{Label: "Cooldown", Value: 120, Unit: "s"},
					},
					Times: action.Casts,
				})
			}
			continue
		}
		entry := tutor.Finding{
			Category: category, Entity: action.Entity, Title: rule.spell.Name, Focus: "Cast frequency",
			Metrics: metrics, Times: action.Casts,
		}
		if len(metrics) > 1 && metrics[1].Value / *metrics[1].Reference < float64(len(action.Casts))/action.SimCasts {
			entry.Focus = "Aura uptime"
		}
		if without, ok := r.Without[rule.spell.Name]; ok && r.Baseline.DPS > without {
			entry.DPS = shortfall * (r.Baseline.DPS - without)
		}
		findings = append(findings, entry)
	}
	if category == tutor.Cooldown {
		for _, action := range r.Actions {
			if action.Entity.ItemID == 0 || !action.Tracked || action.SimCasts < 0.8 || float64(len(action.Casts))+0.6 >= action.SimCasts {
				continue
			}
			findings = append(findings, tutor.Finding{
				Category: category, Entity: action.Entity, Title: action.Name, Focus: "Item activation",
				Metrics: []tutor.FindingMetric{{
					Label: "Activations", Value: float64(len(action.Casts)), Reference: &action.SimCasts, ReferenceLabel: "sim",
				}},
				Times: action.Casts,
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
	total := float64(windows)
	return &tutor.Finding{
		Category: tutor.Rotation, Entity: tutor.Entity{SpellID: mark.ID}, Title: "Death Mark without bleed ticks", Focus: "Bleed overlap", IssueAt: empty,
		Metrics: []tutor.FindingMetric{{Label: "Windows without ticks", Value: float64(len(empty)), Reference: &total}},
		Times:   empty,
	}
}

func reviewExecution(r tutor.Review) []tutor.Finding {
	var findings []tutor.Finding
	previous, longest, gapStart := 0.0, 0.0, 0.0
	swings, parries, samples, capped := 0, 0, 0, 0
	death := -1.0
	var parryTimes, capTimes []float64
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
				capTimes = append(capTimes, at)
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
			parryTimes = append(parryTimes, at)
		}
	}
	if death >= 0 && r.Pull.Seconds-death >= 3 {
		findings = append(findings, tutor.Finding{
			Category: tutor.Execution, Title: "Death", Focus: "Survival", IssueAt: []float64{death},
			Metrics: []tutor.FindingMetric{{Label: "Time remaining", Value: r.Pull.Seconds - death, Unit: "s"}},
			Times:   []float64{death},
		})
	}
	if longest >= 5 && swings >= 3 {
		findings = append(findings, tutor.Finding{
			Category: tutor.Execution, Title: "Melee downtime", Focus: "Melee uptime", IssueAt: []float64{gapStart},
			Metrics: []tutor.FindingMetric{{Label: "Longest swing gap", Value: longest, Unit: "s"}},
			Times:   []float64{gapStart, gapStart + longest},
		})
	}
	if parries >= 2 {
		total := float64(swings)
		findings = append(findings, tutor.Finding{
			Category: tutor.Execution, Title: "Parried swings", Focus: "Positioning", IssueAt: parryTimes,
			Metrics: []tutor.FindingMetric{{Label: "Parried / total", Value: float64(parries), Reference: &total}},
		})
	}
	if capped >= 3 && float64(capped)/float64(samples) >= 0.1 {
		total := float64(samples)
		findings = append(findings, tutor.Finding{
			Category: tutor.Execution, Title: "Energy cap", Focus: "Energy spend", IssueAt: capTimes,
			Metrics: []tutor.FindingMetric{{Label: "Capped / samples", Value: float64(capped), Reference: &total}},
		})
	}
	return findings
}
