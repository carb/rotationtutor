package tutor

import (
	"rotationtutor/internal/combatlog"
	"time"
)

// A poison follows the attack that triggered it. Use only hand-specific
// attacks, never white swings or periodic ticks. Positive votes favor MH.
func poisonHands(pull combatlog.Pull, target string) map[int32]int {
	votes := map[int32]int{}
	var strike time.Duration
	hand := 0
	for _, e := range pull.Events {
		if e.Source != pull.Player.GUID || e.Target != target {
			continue
		}
		if e.Kind == "SPELL_DAMAGE" && e.Amount > 0 {
			switch e.ID {
			case 16511, 14278, 10610:
				strike, hand = e.At, 1 // Hemorrhage, Ghostly Strike, Windfury
			case 1329549:
				strike, hand = e.At, -1 // Shank
			}
		}
		if hand == 0 || e.At < strike || e.At-strike > 80*time.Millisecond {
			continue
		}
		switch e.ID {
		case 11337:
			if e.Kind != "SPELL_DAMAGE" {
				continue
			}
		case 11354, 25349:
			if e.Kind != "SPELL_AURA_APPLIED" && e.Kind != "SPELL_AURA_REFRESH" && e.Kind != "SPELL_AURA_APPLIED_DOSE" {
				continue
			}
		default:
			continue
		}
		votes[e.ID] += hand
		hand = 0
	}
	return votes
}
