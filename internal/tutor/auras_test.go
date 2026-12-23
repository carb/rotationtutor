package tutor

import (
	"testing"
	"time"

	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/effects"
)

func TestPrepullEvidence(t *testing.T) {
	pull := combatlog.Pull{Encounter: combatlog.Encounter{Seconds: 100}, Player: combatlog.Unit{GUID: "player"},
		Prepull: []effects.Window{
			{Spell: 1, Name: "Observed", Start: -time.Minute, End: 20 * time.Second},
			{Spell: 2, Name: "Estimated", Start: -time.Second, End: time.Minute, Estimated: true},
		},
		Events: []combatlog.Event{
			{ID: 1, Name: "Observed", Target: "player", Kind: "SPELL_AURA_REMOVED", Aura: "BUFF", At: 20 * time.Second},
			{ID: 1, Name: "Observed", Target: "player", Kind: "SPELL_AURA_APPLIED", Aura: "BUFF", At: 90 * time.Second},
		},
	}
	direct := collectAuras(pull, "boss", false)
	if len(direct) != 1 || direct[0].Seconds != 30 || direct[0].Prepull != -60 || len(direct[0].Windows) != 2 {
		t.Fatalf("overlapping evidence %+v", direct)
	}
	estimated := collectAuras(pull, "boss", true)
	if len(estimated) != 2 || !estimated[0].Estimated || estimated[0].Applied || estimated[0].Seconds != 60 {
		t.Fatalf("estimated aura %+v", estimated)
	}
}
