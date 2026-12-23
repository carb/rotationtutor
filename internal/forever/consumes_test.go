package forever

import (
	"slices"
	"strings"
	"testing"

	"rotationtutor/internal/tutor"

	"github.com/wowsims/forever/sim/core"
	pb "github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/simsignals"
	"github.com/wowsims/forever/sim/core/spelldata"
)

func TestSlayingPotionExpiry(t *testing.T) {
	c := testCatalog(t)
	if _, err := NewEngine(c); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		npc, spell int32
		end        int
		want       []string
	}{
		{"Chillhowl", 259867, 1252559, 164315, []string{"[-135.69]", "Completed cast {ItemID: 250955}", "Completed cast {ItemID: 250943}", "{SpellID: 1252559} +180 AttackPower"}},
		{"Umbrinoth", 259913, 11406, 14511, []string{"[-285.49]", "Completed cast {ItemID: 9224}", "[14.51] [ (#1)] Aura faded: {SpellID: 11406}"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i := chillhowlInput()
			i.Target.NPCID = tc.npc
			i.Auras = []tutor.Aura{{Side: "Player buff", ID: tc.spell, Prepull: float64(tc.end)/1000 - 300, Estimated: true}}
			i.Casts = map[int32][]float64{tutor.FrenzySpellID: {1.4}}
			r, err := makeRequest(i)
			if err != nil {
				t.Fatal(err)
			}
			c.configureObserved(r, i, &tutor.Model{})
			r.SimOptions.Iterations = 1
			r.SimOptions.DebugFirstIteration = true
			logs := core.RunSim(r, nil, simsignals.CreateSignals()).Logs
			for _, want := range tc.want {
				if !strings.Contains(logs, want) {
					t.Error("missing", want)
				}
			}
		})
	}
}

func TestRejectUncertainPotion(t *testing.T) {
	c := testCatalog(t)
	if _, err := NewEngine(c); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, mode string
		spell      int32
		at         float64
	}{
		{"strict", "observed", 1252559, -135},
		{"cooldown", "raid", 1252559, -60},
		{"wrong creature", "raid", 11406, -135},
		{"expired", "raid", 1252559, -301},
	} {
		i := chillhowlInput()
		i.Options.BuffMode = tc.mode
		i.Casts = map[int32][]float64{tutor.FrenzySpellID: {1.4}}
		i.Auras = []tutor.Aura{{Side: "Player buff", ID: tc.spell, Estimated: true, Prepull: tc.at}}
		r, err := makeRequest(i)
		if err != nil {
			t.Fatal(err)
		}
		m := &tutor.Model{}
		c.configureObserved(r, i, m)
		if m.Buffs[tutor.AuraKey(i.Auras[0])] != "" {
			t.Error(tc.name)
		}
	}
}

func TestCatalogConsumes(t *testing.T) {
	c := testCatalog(t)
	if _, err := NewEngine(c); err != nil {
		t.Fatal(err)
	}
	i := chillhowlInput()
	r, err := makeRequest(i)
	if err != nil {
		t.Fatal(err)
	}
	p := r.Raid.Parties[0].Players[0]
	for spell, item := range map[int32]int32{1245249: 247755, 17038: 12820, 17538: 13452, 16323: 12451, 25804: 21151} {
		a := tutor.Aura{Side: "Player buff", ID: spell, Prepull: -50, Coverage: .95}
		if c.persistent(p, a) {
			t.Error("partial consume treated as permanent", spell)
		}
		a.Coverage = 1
		if !c.persistent(p, a) || !slices.Contains(p.Consumables.ExtraIds, item) {
			t.Fatal("missing", spell, item)
		}
		before := slices.Clone(p.Consumables.ExtraIds)
		if !c.persistent(p, a) || !slices.Equal(before, p.Consumables.ExtraIds) {
			t.Errorf("reapplying spell %d changed consumables or failed", spell)
		}
	}
	if len(p.Consumables.ExtraIds) != 5 {
		t.Fatal(p.Consumables.ExtraIds)
	}
}

func TestTimedStatEffects(t *testing.T) {
	c := testCatalog(t)
	if _, err := NewEngine(c); err != nil {
		t.Fatal(err)
	}
	i := chillhowlInput()
	for _, id := range []int32{17538, 21850} {
		i.Auras = append(i.Auras, tutor.Aura{Side: "Player buff", ID: id, Prepull: -3580, Coverage: 20 / i.Duration, Windows: []tutor.Window{{End: 20}}})
	}
	r, err := makeRequest(i)
	if err != nil {
		t.Fatal(err)
	}
	c.configureObserved(r, i, &tutor.Model{})
	r.SimOptions.Iterations = 1
	r.SimOptions.DebugFirstIteration = true
	logs := core.RunSim(r, nil, simsignals.CreateSignals()).Logs
	for _, id := range []string{"{ItemID: 13452}", "{SpellID: 9885, Tag: -1}"} {
		if !strings.Contains(logs, "Cancelling aura "+id) {
			t.Error("missing expiry", id)
		}
	}
}

func TestEffectCatalog(t *testing.T) {
	c := testCatalog(t)
	finite, consumables := 0, 0
	for _, spell := range spelldata.All() {
		if c.Duration(spell.ID) > 0 {
			finite++
			if c.byBuff[spell.ID] != nil {
				consumables++
			}
		}
	}
	fields := map[string]bool{}
	for id, b := range c.buffs {
		if id <= 0 || !b.apply(&pb.RaidBuffs{}, &pb.PartyBuffs{}, &pb.IndividualBuffs{}) {
			t.Errorf("unusable buff mapping %d: %+v", id, b)
		}
		fields[string(b.field)] = true
	}
	t.Logf("%d finite spell durations, %d resolved consumable spells with durations, %d buff IDs across %d settings", finite, consumables, len(c.buffs), len(fields))
	if c.Duration(-1) != 0 || c.byBuff[1249519] != nil {
		t.Fatal("unknown duration or ambiguous Well Fed resolved as exact")
	}
}
