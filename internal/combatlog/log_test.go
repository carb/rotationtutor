package combatlog

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestForeverTimestampAndPower(t *testing.T) {
	for _, timestamp := range []string{"12/22/2026 8:10:11.750-5  ", "12/22/2026 8:10:11.75010\t", "12/22 8:10:11.750  "} {
		rec, ok := readRecord([]byte(timestamp + `SPELL_CAST_SUCCESS,Player-1-a,"Rogue",0x511,0x0,Creature-1-a,"Boss",0xa48,0x0,16511,"Hemorrhage",1,Player-1-a,0000000000000000,1000,2000,1100,0,3731,0,0,0,3,950,1000,35,1.1,2.2,3,4,60`))
		if !ok || rec.at.Nanosecond() != int(750*time.Millisecond) {
			t.Fatalf("timestamp %q: %#v", timestamp, rec)
		}
		event, advanced, valid := parseEvent(rec.row, 0, true)
		if !valid || !advanced || event.InfoGUID != "Player-1-a" || event.Energy != 95 || event.MaxEnergy != 100 {
			t.Fatalf("bad advanced sample: %#v", event)
		}
	}
}

func TestUnterminatedEncounter(t *testing.T) {
	input := strings.Join([]string{
		`12/22/2026 8:10:00.000-5  ENCOUNTER_START,1,"Boss",14,20`,
		`12/22/2026 8:10:04.000-5  SWING_MISSED,Player-1-a,"Rogue",0x511,0x0,Creature-1-a,"Boss",0xa48,0x0,PARRY,nil`,
		`12/22/2026 8:10:16.000-5  SWING_MISSED,Player-1-a,"Rogue",0x511,0x0,Creature-1-a,"Boss",0xa48,0x0,PARRY,nil`,
		`12/22/2026 8:12:04.000-5  SWING_MISSED,Player-1-a,"Rogue",0x511,0x0,Creature-1-a,"Trash",0xa48,0x0,PARRY,nil`,
	}, "\n")
	log := NewReader(nil)
	pulls, err := log.List(context.Background(), strings.NewReader(input))
	if err != nil || len(pulls) != 1 || pulls[0].Seconds != 16 || !pulls[0].InferredEnd {
		t.Fatalf("inferred encounter %#v, %v", pulls, err)
	}
}

func TestBuildPerSegment(t *testing.T) {
	input := strings.Join([]string{
		`12/22/2026 8:09:00.000-5  COMBAT_LOG_VERSION,22,ADVANCED_LOG_ENABLED,1,BUILD_VERSION,1.59.3.12345,PROJECT_ID,18`,
		`12/22/2026 8:10:00.000-5  ENCOUNTER_START,1,"Boss",14,20`,
		`12/22/2026 8:10:02.000-5  SWING_MISSED,Player-1-a,"Rogue",0x511,0x0,Creature-1-a,"Boss",0xa48,0x0,PARRY,nil`,
		`12/22/2026 8:10:04.000-5  ENCOUNTER_END,1,"Boss",14,20,1`,
		`12/23 8:09:00.000  COMBAT_LOG_VERSION,22,ADVANCED_LOG_ENABLED,1`,
		`12/23 8:10:00.000  ENCOUNTER_START,1,"Boss",14,20`,
		`12/23 8:10:02.000  SWING_MISSED,Player-1-a,"Rogue",0x511,0x0,Creature-1-a,"Boss",0xa48,0x0,PARRY,nil`,
		`12/23 8:10:04.000  ENCOUNTER_END,1,"Boss",14,20,1`,
	}, "\n")
	pulls, err := NewReader(nil).List(context.Background(), strings.NewReader(input))
	if err != nil || len(pulls) != 2 || pulls[0].Log.Build != "1.59.3.12345" || pulls[0].Log.Date != "2026-12-22" || pulls[1].Log.Build != "" || pulls[1].Log.Date != "" {
		t.Fatal(pulls, err)
	}
}

func TestEnergize(t *testing.T) {
	row := strings.Split("SPELL_ENERGIZE,Player-1-a,Rogue,0,0,Player-1-a,Rogue,0,0,27788,Rogue Armor Energize,1,20,3,3,0", ",")
	e, _, ok := parseEvent(row, 0, true)
	if !ok || e.Kind != "RESOURCE_GAIN" || e.Gain != 17 || e.GainResource != "Energy" {
		t.Fatal(e)
	}
	if _, _, ok := parseEvent(row[:13], 0, true); ok {
		t.Fatal("accepted truncated gain")
	}
}
