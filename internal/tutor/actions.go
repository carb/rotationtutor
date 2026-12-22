package tutor

import (
	"cmp"
	"fmt"
	"slices"
)

func buildActions(input Input, baseline Comparison, actualNames map[int32]string) []Action {
	duration := input.Duration
	actual := input.Actual
	actions := make([]Action, 0)
	bench := map[string]Sample{}
	for _, sample := range baseline.Actions {
		name := sample.Name
		if name == "" {
			name = actualNames[sample.SpellID]
		}
		if name == "" {
			name = fmt.Sprintf("Spell %d", sample.SpellID)
		}
		prior := bench[name]
		prior.DPS += sample.DPS
		prior.Casts += sample.Casts
		prior.Uptime = max(prior.Uptime, sample.Uptime)
		prior.ItemID = max(prior.ItemID, sample.ItemID)
		prior.SpellID = max(prior.SpellID, sample.SpellID)
		prior.LogIDs = append(prior.LogIDs, sample.LogIDs...)
		bench[name] = prior
	}
	spellByName := make(map[string]int32)
	for id, name := range actualNames {
		spellByName[name] = max(spellByName[name], id)
	}
	for name, sample := range bench {
		log := actual[name]
		if sample.ItemID > 0 && len(sample.LogIDs) > 0 {
			log.Casts = nil
			seen := itemUseTimes(input, sample.LogIDs)
			log.Casts = seen

		}
		if sample.DPS >= 0.5 || log.Damage > 0 || sample.Casts >= 0.5 || len(log.Casts) > 0 {
			actions = append(actions, Action{
				Entity: Entity{SpellID: sample.SpellID, ItemID: sample.ItemID}, Name: name,
				DPS: log.Damage / duration, Benchmark: sample.DPS, Casts: log.Casts, SimCasts: sample.Casts,
				Uptime: sample.Uptime, Tracked: sample.ItemID == 0 || len(sample.LogIDs) > 0,
			})
		}
	}
	for name, log := range actual {
		if _, exists := bench[name]; !exists && (log.Damage > 0 || len(log.Casts) > 0) {
			actions = append(actions, Action{
				Entity: Entity{SpellID: spellByName[name]}, Name: name, DPS: log.Damage / duration,
				Casts: log.Casts, Tracked: true,
			})
		}
	}

	slices.SortFunc(actions, func(a, b Action) int {
		if n := cmp.Compare(max(b.DPS, b.Benchmark), max(a.DPS, a.Benchmark)); n != 0 {
			return n
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return actions
}

func itemUseTimes(input Input, ids []int32) []float64 {
	var times []float64
	for _, id := range ids {
		times = append(times, input.Casts[id]...)
	}
	for _, aura := range input.Auras {
		if aura.Side != "Player buff" || !aura.Applied || !slices.Contains(ids, aura.ID) {
			continue
		}
		for _, window := range aura.Windows {
			times = append(times, window.Start)
		}
	}
	slices.Sort(times)
	uses := times[:0]
	for _, at := range times {
		if len(uses) == 0 || at-uses[len(uses)-1] > 1 {
			uses = append(uses, at)
		}
	}
	return uses
}
