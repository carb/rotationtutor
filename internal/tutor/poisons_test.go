package tutor

import (
	"rotationtutor/internal/combatlog"
	"testing"
	"time"
)

func TestPoisonHands(t *testing.T) {
	pull := combatlog.Pull{Player: combatlog.Unit{GUID: "me"}}
	appendEvent := func(ms int, id int32, kind string) {
		pull.Events = append(pull.Events, combatlog.Event{At: time.Duration(ms) * time.Millisecond, Source: "me", Target: "boss", Amount: 1, Kind: kind, ID: id})
	}
	appendEvent(100, 16511, "SPELL_DAMAGE")
	appendEvent(132, 11354, "SPELL_AURA_APPLIED")
	appendEvent(134, 11354, "SPELL_AURA_APPLIED_DOSE")
	appendEvent(500, 1329549, "SPELL_DAMAGE")
	appendEvent(532, 11337, "SPELL_DAMAGE")
	appendEvent(700, 10610, "SPELL_DAMAGE")
	appendEvent(713, 11354, "SPELL_PERIODIC_DAMAGE")
	appendEvent(890, 11337, "SPELL_DAMAGE")
	got := poisonHands(pull, "boss")
	if got[11354] != 1 || got[11337] != -1 {
		t.Fatal(got)
	}
}
