package forever

import (
	"strings"
	"testing"
	"time"

	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/simsignals"
	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/tutor"
)

func TestSlayingPotionExpiry(t *testing.T) {
	if _, err := NewEngine(); err != nil {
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
			i.PotionEvents = []combatlog.Event{{Kind: "removebuff", ID: tc.spell, At: time.Duration(tc.end) * time.Millisecond}}
			i.Casts = map[int32][]float64{tutor.FrenzySpellID: {1.4}}
			r, err := makeRequest(i)
			if err != nil {
				t.Fatal(err)
			}
			configureObserved(r, i, &tutor.Model{})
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
	if _, err := NewEngine(); err != nil {
		t.Fatal(err)
	}
	fade := combatlog.Event{Kind: "removebuff", ID: 1252559, At: 164 * time.Second}
	for _, tc := range []struct {
		name, mode string
		events     []combatlog.Event
	}{
		{"strict", "observed", []combatlog.Event{fade}},
		{"death", "raid", []combatlog.Event{fade, {Kind: "death", At: fade.At + 30*time.Millisecond}}},
		{"cooldown", "raid", []combatlog.Event{{Kind: "cast", ID: 1252559, At: -60 * time.Second}}},
		{"later use", "raid", []combatlog.Event{{Kind: "cast", ID: 1252559, At: 100 * time.Second}, fade}},
		{"wrong creature", "raid", []combatlog.Event{{Kind: "removebuff", ID: 11406, At: 14 * time.Second}}},
	} {
		i := chillhowlInput()
		i.Options.BuffMode = tc.mode
		i.Casts = map[int32][]float64{tutor.FrenzySpellID: {1.4}}
		i.PotionEvents = tc.events
		r, err := makeRequest(i)
		if err != nil {
			t.Fatal(err)
		}
		if item, _ := prepullPotion(r, i); item != 0 {
			t.Error(tc.name, item)
		}
	}
}
