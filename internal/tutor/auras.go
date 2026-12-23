package tutor

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"rotationtutor/internal/combatlog"
)

func AuraKey(a Aura) string { return fmt.Sprintf("%s:%d", a.Side, a.ID) }

type Window struct{ Start, End float64 }

func collectAuras(pull combatlog.Pull, target string, estimate bool) []Aura {
	type key struct {
		side   string
		id     int32
		source string
	}
	type auraState struct {
		aura   Aura
		active bool
		seen   bool
		start  float64
		spans  []Window
	}
	states := map[key]*auraState{}
	for _, event := range pull.Events {
		if event.At.Seconds() > pull.Seconds {
			continue
		}
		var side string
		switch {
		case event.Target == pull.Player.GUID && event.Aura == "BUFF":
			side = "Player buff"
		case event.Target == target && event.Aura == "DEBUFF":
			side = "Target debuff"
		case event.Target == pull.Player.GUID && event.Aura == "DEBUFF":
			side = "Player debuff"
		default:
			continue
		}
		source := event.Source
		if side == "Target debuff" && source == pull.Player.GUID {
			side = "Your target debuff"
		}
		if strings.EqualFold(event.Name, "Sunder Armor") {
			side = "Target debuff"
			source = ""
		}
		k := key{side, event.ID, source}
		state := states[k]
		if state == nil {
			state = &auraState{aura: Aura{ID: event.ID, Name: event.Name, Side: side, Personal: source == pull.Player.GUID}}
			states[k] = state
		}
		at := max(0, event.At.Seconds())
		switch event.Kind {
		case "SPELL_AURA_APPLIED", "SPELL_AURA_REFRESH", "SPELL_AURA_APPLIED_DOSE", "SPELL_AURA_REMOVED_DOSE":
			if !state.active {
				state.active, state.start = true, at
			}
			state.aura.Applied = true
		case "SPELL_AURA_REMOVED":
			if state.active || !state.seen {
				state.spans = append(state.spans, Window{state.start, at})
			}
			state.active = false
			state.start = 0
		}
		state.seen = true
	}
	combined := map[string]*auraState{}
	for _, state := range states {
		if state.active {
			state.spans = append(state.spans, Window{state.start, pull.Seconds})
		}
		k := AuraKey(state.aura)
		if full := combined[k]; full != nil {
			full.aura.Personal = full.aura.Personal && state.aura.Personal
			full.spans = append(full.spans, state.spans...)
			full.aura.Applied = full.aura.Applied || state.aura.Applied
		} else {
			combined[k] = state
		}
	}
	// Union pre-pull evidence with the in-fight stream, including snapshots
	// and removal-only spans. A reconstructed window is never a logged cast.
	for _, w := range pull.Prepull {
		if w.Estimated && !estimate {
			continue
		}
		a := Aura{ID: w.Spell, Name: w.Name, Side: "Player buff"}
		key := AuraKey(a)
		state := combined[key]
		if state == nil {
			state = &auraState{aura: a}
			combined[key] = state
		}
		if state.aura.Prepull == 0 {
			state.aura.Prepull = w.Start.Seconds()
			state.aura.Estimated = w.Estimated
			state.aura.Applied = state.aura.Applied || !w.Estimated
		}
		state.spans = append(state.spans, Window{0, min(pull.Seconds, w.End.Seconds())})
	}
	auras := make([]Aura, 0, len(combined))
	for _, state := range combined {
		slices.SortFunc(state.spans, func(a, b Window) int { return cmp.Compare(a.Start, b.Start) })
		end := 0.0
		for _, segment := range state.spans {
			if segment.End <= max(end, segment.Start) {
				continue
			}
			state.aura.Seconds += segment.End - max(end, segment.Start)
			if n := len(state.aura.Windows); n > 0 && segment.Start <= end {
				state.aura.Windows[n-1].End = segment.End
			} else {
				state.aura.Windows = append(state.aura.Windows, segment)
			}
			end = segment.End
		}
		state.aura.Coverage = state.aura.Seconds / pull.Seconds
		if state.aura.Seconds > 0 || state.aura.Applied {
			auras = append(auras, state.aura)
		}
	}
	slices.SortFunc(auras, func(a, b Aura) int {
		if n := strings.Compare(a.Side, b.Side); n != 0 {
			return n
		}
		if n := cmp.Compare(b.Coverage, a.Coverage); n != 0 {
			return n
		}
		if n := strings.Compare(a.Name, b.Name); n != 0 {
			return n
		}
		return int(a.ID - b.ID)
	})
	return auras
}
