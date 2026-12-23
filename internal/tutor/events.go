package tutor

import (
	"time"

	"rotationtutor/internal/combatlog"
)

// AttackPower is a source snapshot. WCL may report the target's stats
// on damage instead, so pair only matching cast and damage records.
type TraceEvent struct {
	Bonus       bool    `json:"bonus,omitempty"`
	Power       float64 `json:"power,omitempty"`
	MaxPower    int     `json:"maxPower,omitempty"`
	Entity      Entity  `json:"entity"`
	At          float64 `json:"at"`
	Name        string  `json:"name"`
	Result      string  `json:"result"`
	Amount      float64 `json:"amount,omitempty"`
	AttackPower float64 `json:"ap,omitempty"`
}

func raidEvents(pull combatlog.Pull, target string) []TraceEvent {
	var rows []TraceEvent
	casts := map[int32]combatlog.Event{}
	for _, e := range pull.Events {
		if e.At < 0 || e.At.Seconds() > pull.Seconds {
			continue
		}
		row := TraceEvent{At: e.At.Seconds(), Name: e.Name}
		switch {
		case e.Kind == "RESOURCE_GAIN" && e.Target == pull.Player.GUID:
			row.Name, row.Entity = castIdentity(e.ID, e.Name)
			row.Result = e.GainResource
			row.Amount = float64(e.Gain)
			if e.InfoGUID == pull.Player.GUID && e.PowerName == row.Result {
				row.Power, row.MaxPower = float64(e.Power), e.MaxPower
			}
		case !pull.FromReport || e.Source != pull.Player.GUID:
			continue
		case e.Target == pull.Player.GUID && (e.ID == 20007 || e.ID == 16551):
			row.Entity.SpellID = e.ID
			switch e.Kind {
			case "SPELL_AURA_APPLIED":
				row.Result = "Gain"
			case "SPELL_AURA_REFRESH":
				row.Result = "Refresh"
			case "SPELL_AURA_REMOVED":
				row.Result = "Fade"
			default:
				continue
			}
		case e.Target == target && (e.ID == 16511 || e.Kind == "SWING_CAST" || e.Kind == "SWING_DAMAGE" || e.Kind == "SWING_MISSED"):
			id := e.ID
			if id == 1 {
				id = 0
			}
			if e.Kind == "SWING_CAST" || e.Kind == "SPELL_CAST_SUCCESS" {
				casts[id] = e
				continue
			}
			if e.Outcome == "" {
				continue
			}
			row.Entity.SpellID = id
			row.Result = e.Outcome
			row.Amount = e.Amount
			row.AttackPower = float64(e.AttackPower)
			if c, ok := casts[id]; ok && e.At >= c.At && e.At-c.At <= 100*time.Millisecond && row.AttackPower == 0 {
				row.AttackPower = float64(c.AttackPower)
			}
			delete(casts, id)
		default:
			continue
		}
		rows = append(rows, row)
	}
	return rows
}
