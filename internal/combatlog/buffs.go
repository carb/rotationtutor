package combatlog

import (
	"slices"
	"time"

	"rotationtutor/internal/effects"
)

// Use the same pre-pull reconstruction as the report importer. Keep
// in-fight events intact for measured uptime and the combat timeline.
func reconstructBuffs(p *Pull, durations effects.Durations) {
	var history []effects.Event
	names := map[int32]string{}
	for _, e := range p.Events {
		if e.Target != p.Player.GUID || e.At.Seconds() > p.Seconds {
			continue
		}
		obs := effects.Event{Spell: e.ID, Source: e.Source, At: e.At}
		if e.Kind == "UNIT_DIED" {
			obs.Kind = effects.Death
		} else {
			if e.Aura != "BUFF" {
				continue
			}
			switch e.Kind {
			case "SPELL_AURA_APPLIED", "SPELL_AURA_REFRESH":
				obs.Kind = effects.Gain
			case "SPELL_AURA_REMOVED":
				obs.Kind = effects.Fade
			default:
				continue
			}
			names[e.ID] = e.Name
		}
		history = append(history, obs)
	}
	p.Prepull = effects.AtPull(history, durations)
	for i, w := range p.Prepull {
		p.Prepull[i].Name = names[w.Spell]
	}
	// Unknown durations retain the reader's original one-hour lookback.
	p.Events = slices.DeleteFunc(p.Events, func(e Event) bool {
		return e.At < 0 && (e.At < -time.Hour || e.Kind == "UNIT_DIED" || (e.Aura == "BUFF" && durations.Duration(e.ID) > 0))
	})
}
