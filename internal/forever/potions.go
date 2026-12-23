package forever

import (
	"fmt"
	"slices"

	pb "github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/spelldata"
	"rotationtutor/internal/tutor"
)

// Schedule the actual item so WoWSims applies its target restriction,
// expiration and shared potion cooldown to the benchmark and replay.
func prepullPotion(req *pb.RaidSimRequest, input tutor.Input) (int32, string) {
	if len(input.PotionEvents) == 0 || len(req.GetEncounter().GetTargets()) == 0 {
		return 0, ""
	}
	var spell, item int32
	switch req.Encounter.Targets[0].MobType {
	case pb.MobType_MobTypeBeast:
		spell, item = 1252559, 250955
	case pb.MobType_MobTypeDemon:
		spell, item = 11406, 9224
	default:
		return 0, ""
	}
	p := req.Raid.Parties[0].Players[0]
	if p.Rotation == nil || slices.ContainsFunc(p.Rotation.PrepullActions, func(a *pb.APLPrepullAction) bool {
		return a.GetAction().GetCastSpell().GetSpellId().GetItemId() == item
	}) {
		return 0, ""
	}
	row := spelldata.MustFind(spell)
	duration := row.Duration().Seconds()
	at, source := potionTime(input, spell, duration)
	if at >= 0 || at <= -duration {
		return 0, ""
	}
	if casts := input.Casts[tutor.FrenzySpellID]; len(casts) > 0 && casts[0] < at+row.CategoryCooldown().Seconds() {
		return 0, ""
	}
	if !slices.Contains(p.Consumables.Potions, item) {
		p.Consumables.Potions = append(p.Consumables.Potions, item)
	}
	when := fmt.Sprintf("%.3fs", at)
	p.Rotation.PrepullActions = append(p.Rotation.PrepullActions, &pb.APLPrepullAction{
		DoAtValue: &pb.APLValue{Value: &pb.APLValue_Const{Const: &pb.APLValueConst{Val: when}}},
		Action:    &pb.APLAction{Action: &pb.APLAction_CastSpell{CastSpell: &pb.APLActionCastSpell{SpellId: &pb.ActionID{RawId: &pb.ActionID_ItemId{ItemId: item}}}}},
	})
	return item, source + " · " + when
}

// A cast or gain before the pull is direct evidence. Otherwise use a removal
// only in estimate mode, assuming the full spell duration. Death clears buffs
// and can be logged slightly after their removals.
func potionTime(input tutor.Input, spell int32, duration float64) (float64, string) {
	var at float64
	for _, e := range input.PotionEvents {
		t := e.At.Seconds()
		if e.Kind == "death" && t < 0 {
			at = 0
			continue
		}
		if e.ID != spell {
			continue
		}
		if t < 0 {
			switch e.Kind {
			case "applybuff", "refreshbuff", "cast":
				at = t
			case "removebuff":
				at = 0
			}
			continue
		}
		if e.Kind != "removebuff" {
			break
		}
		if at != 0 {
			if t < min(input.Duration, at+duration)-0.1 {
				return 0, ""
			}
			break
		}
		if input.Options.BuffMode != "raid" {
			return 0, ""
		}
		// An expiry in a later encounter needs corroborating evidence. A
		// second potion early in the fight bounds the possible pre-pull use.
		if t >= input.Duration && len(input.Casts[tutor.FrenzySpellID]) == 0 {
			return 0, ""
		}
		for _, other := range input.PotionEvents {
			if other.Kind == "death" && other.At.Seconds() >= t-duration && other.At.Seconds() <= t+1 {
				return 0, ""
			}
		}
		return t - duration, "Estimated · aura expiry"
	}
	return at, "Pre-pull cast"
}
