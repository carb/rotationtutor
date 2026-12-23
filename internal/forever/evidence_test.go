package forever

import (
	"context"
	"slices"
	"testing"

	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/tutor"

	pb "github.com/wowsims/forever/sim/core/proto"
)

func testCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func TestRaidEvidence(t *testing.T) {
	catalog := testCatalog(t)
	if _, err := NewEngine(catalog); err != nil {
		t.Fatal(err)
	}
	input := tutor.Input{
		RaidHints:    []int32{11551, 10442, 10627, 21850, 24932, 20906, 20217, 19838},
		DamageSpells: map[int32]bool{11354: true, 11337: true, 10610: true, 15851: true},
		PoisonHands:  map[int32]int{11354: 5, 11337: -2},
		Auras: []tutor.Aura{
			{Side: "Player buff", ID: 1249519, Coverage: 1},
			{Side: "Player buff", ID: 25289, Coverage: 0.3},
			{Side: "Target debuff", ID: 11374, Coverage: 0.88},
			{Side: "Target debuff", ID: 11597, Coverage: 0.98},
		},
	}
	for _, mode := range []string{"observed", "raid"} {
		input.Options.BuffMode = mode
		c := &pb.ConsumesSpec{ExtraIds: []int32{12217}}
		p := &pb.Player{Consumables: c}
		r := &pb.RaidSimRequest{Raid: &pb.Raid{Parties: []*pb.Party{{Players: []*pb.Player{p}}}}}
		catalog.configureObserved(r, input, &tutor.Model{})
		raid := r.Raid.Buffs
		if !raid.WindfuryTotem || !r.Raid.Debuffs.GiftOfArthas || !r.Raid.Debuffs.SunderArmor || raid.BattleShout != 0 || !slices.Equal(c.ExtraIds, []int32{12217}) || c.MhWeaponImbueId != 8985 || c.OhWeaponImbueId != 8928 {
			t.Fatal(mode, r)
		}
		if mode == "observed" && (raid.MarkOfTheWild || c.FoodId != 0 || p.Buffs.GreaterBlessingOfKings) {
			t.Fatal("leaked inferred buffs")
		}
		if mode == "raid" && (!raid.MarkOfTheWild || !raid.TrueshotAura || !raid.LeaderOfThePack || raid.GraceOfAirTotem != 1 || raid.StrengthOfEarthTotem != 1 || !p.Buffs.GreaterBlessingOfKings || p.Buffs.GreaterBlessingOfMight != 1 || c.FoodId != 13934) {
			t.Fatal(r)
		}
	}
	c := &pb.ConsumesSpec{MhWeaponImbueId: 8928}
	inferPoisons(input, c)
	if c.MhWeaponImbueId != 8928 || c.OhWeaponImbueId != 8985 {
		t.Fatal("lost poison override")
	}
}

func chillhowlInput() tutor.Input {
	return tutor.Input{FromReport: true, Duration: 87.133, Target: combatlog.Unit{NPCID: 259867, Name: "Chillhowl"},
		Export: []byte(`{
 "race": "Gnome",
 "talents": "005302011-320003-005230231321101151",
 "class": "Rogue",
 "gear": {
  "items": [
   {
    "id": 226829,
    "enchant": 1508
   },
   {
    "id": 15411,
    "enchant": 904
   },
   {
    "id": 226826,
    "enchant": 2486
   },
   {
    "id": 272414,
    "enchant": 7667
   },
   {
    "id": 252483,
    "enchant": 1891
   },
   {
    "id": 226830,
    "enchant": 7656
   },
   {
    "id": 15063,
    "enchant": 8206
   },
   {
    "id": 272395
   },
   {
    "id": 15062,
    "enchant": 1508
   },
   {
    "id": 226831,
    "enchant": 8737
   },
   {
    "id": 272408
   },
   {
    "id": 19325
   },
   {
    "id": 278487
   },
   {
    "id": 22321
   },
   {
    "id": 12590,
    "enchant": 1900,
    "temporaryEnchant": 1643
   },
   {
    "id": 18392,
    "enchant": 1900,
    "temporaryEnchant": 1643
   },
   {
    "id": 280020
   }
  ]
 }
}`), Options: tutor.Options{Iterations: 100, BuffMode: "raid"},
		RaidHints:    []int32{11551, 10442, 10627, 21850, 24932, 20906, 20217, 19838},
		DamageSpells: map[int32]bool{11354: true, 11337: true, 10610: true, 15851: true},
		Raid:         tutor.TimelineTrack{DPS: 1279.8, Casts: []tutor.TimelineCast{{At: 2, Name: "Hemorrhage", Entity: tutor.Entity{SpellID: 16511}}}},
	}
}

func TestChillhowlEffects(t *testing.T) {
	engine, err := NewEngine(testCatalog(t))
	if err != nil {
		t.Fatal(err)
	}
	input := chillhowlInput()
	req, err := makeRequest(input)
	if err != nil {
		t.Fatal(err)
	}
	if req.Encounter.Targets[0].MobType != pb.MobType_MobTypeBeast {
		t.Fatal("missing Beast bonus")
	}
	model, err := engine.Compare(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Equipment) != 17 || !model.Baseline.Procs[16551] || !model.Baseline.Procs[20007] || !model.Baseline.Procs[1259812] {
		t.Fatal("missing gear, racial or weapon effects", model.Baseline.Procs)
	}
	for _, id := range []int32{10610, 15851, 11337, 11354, 27655} {
		if !slices.ContainsFunc(model.Baseline.Actions, func(a tutor.Sample) bool { return a.SpellID == id && a.DPS > 0 }) {
			t.Errorf("missing damage %d", id)
		}
	}
	if model.Replay == nil || !model.Replay.Mismatch || len(model.Replay.Alternatives) != 0 || len(model.Without) > 0 {
		t.Fatal("unreliable replay gave estimates")
	}
}
