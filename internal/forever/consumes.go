package forever

import (
	"fmt"
	"slices"
	"time"

	"rotationtutor/internal/tutor"

	"github.com/wowsims/forever/sim/common/shared"
	"github.com/wowsims/forever/sim/core"
	pb "github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/spelldata"
)

func (*Catalog) Duration(id int32) time.Duration {
	row := spelldata.Find(id)
	if row == spelldata.Nil || row.DurationMs <= 0 {
		return 0
	}
	return row.Duration()
}

// Multiple items can share an aura. Prefer an exact spell name only when
// unique, and leave ambiguous ranks to explicit settings.
func indexConsumables(items []*pb.Consumable) map[int32]*pb.Consumable {
	choices := map[int32][]*pb.Consumable{}
	for _, item := range items {
		for _, effect := range item.ItemEffects {
			row := spelldata.Find(effect.BuffId)
			if effect.GetOnUse() == nil || row == spelldata.Nil {
				continue
			}
			for _, buff := range shared.ConsumableSpells(row) {
				if buff != spelldata.Nil && !slices.Contains(choices[buff.ID], item) {
					choices[buff.ID] = append(choices[buff.ID], item)
				}
			}
		}
	}
	index := map[int32]*pb.Consumable{}
	for id, all := range choices {
		if len(all) == 1 {
			index[id] = all[0]
			continue
		}
		row := spelldata.Find(id)
		if row == spelldata.Nil {
			continue
		}
		matches := slices.DeleteFunc(all, func(item *pb.Consumable) bool { return item.Name != row.Name })
		if len(matches) == 1 {
			index[id] = matches[0]
		}
	}
	return index
}

func usable(item *pb.Consumable, p *pb.Player) bool {
	return item != nil && core.HasConsumableEffect(item.Id) &&
		(len(item.ClassAllowlist) == 0 || slices.Contains(item.ClassAllowlist, p.Class)) &&
		(len(item.RaceAllowlist) == 0 || slices.Contains(item.RaceAllowlist, p.Race))
}

// Reconstructed partial effects must go through expiringBuff.
func (c *Catalog) persistent(p *pb.Player, a tutor.Aura) bool {
	return (a.Prepull >= 0 || a.Coverage >= 1) && c.addPersistent(p, c.byBuff[a.ID])
}

func (c *Catalog) addPersistent(p *pb.Player, item *pb.Consumable) bool {
	spec := p.Consumables
	if spec == nil || !usable(item, p) {
		return false
	}
	switch item.Type {
	case pb.ConsumableType_ConsumableTypeElixir, pb.ConsumableType_ConsumableTypeFlask, pb.ConsumableType_ConsumableTypeScroll, pb.ConsumableType_ConsumableTypeFood:
	default:
		if !item.CountsWithElixirs {
			return false
		}
	}
	for _, id := range slices.Concat([]int32{spec.FlaskId, spec.FoodId}, spec.ElixirIds, spec.ExtraIds) {
		if id == item.Id {
			return true
		}
		if item.GroupKey != "" && c.consumables[id].GetGroupKey() == item.GroupKey {
			return false
		}
	}
	if item.Type == pb.ConsumableType_ConsumableTypeFlask {
		if spec.FlaskId != 0 {
			return false
		}
		spec.FlaskId = item.Id
	} else {
		spec.ExtraIds = append(spec.ExtraIds, item.Id)
	}
	return true
}

func (c *Catalog) scheduleConsumes(req *pb.RaidSimRequest, input tutor.Input, model *tutor.Model, add func(int32, string)) {
	if len(req.GetEncounter().GetTargets()) == 0 {
		return
	}
	p := req.Raid.Parties[0].Players[0]
	mob := req.Encounter.Targets[0].MobType
	for _, a := range input.Auras {
		if a.Side != "Player buff" || a.Prepull >= 0 || (a.Estimated && input.Options.BuffMode != "raid") {
			continue
		}
		item := c.byBuff[a.ID]
		if !usable(item, p) || p.Rotation == nil || len(item.ItemEffects) != 1 || item.ItemEffects[0].BuffId != a.ID {
			continue
		}
		if len(item.MobTypeStats) > 0 && !slices.ContainsFunc(item.MobTypeStats, func(s *pb.MobTypeStats) bool { return slices.Contains(s.MobTypes, mob) }) {
			continue
		}
		var ids *[]int32
		switch item.Type {
		case pb.ConsumableType_ConsumableTypePotion:
			ids = &p.Consumables.Potions
		case pb.ConsumableType_ConsumableTypeConjured:
			ids = &p.Consumables.ConjuredItems
		default:
			continue
		}
		row := spelldata.Find(a.ID)
		if row == spelldata.Nil || a.Prepull+row.Duration().Seconds() <= 0 {
			continue
		}
		if len(a.Windows) > 0 && a.Windows[0].End+0.1 < min(input.Duration, a.Prepull+row.Duration().Seconds()) {
			continue
		}
		if c.conflicts(input, p, a, row, item) {
			continue
		}
		if !slices.Contains(*ids, item.Id) {
			*ids = append(*ids, item.Id)
		}
		when := fmt.Sprintf("%.3fs", a.Prepull)
		id := &pb.ActionID{RawId: &pb.ActionID_ItemId{ItemId: item.Id}}
		p.Rotation.PrepullActions = append(p.Rotation.PrepullActions, &pb.APLPrepullAction{
			DoAtValue: &pb.APLValue{Value: &pb.APLValue_Const{Const: &pb.APLValueConst{Val: when}}},
			Action:    &pb.APLAction{Action: &pb.APLAction_CastSpell{CastSpell: &pb.APLActionCastSpell{SpellId: id}}},
		})
		source := "Pre-pull gain"
		if a.Estimated {
			source = "Estimated · aura expiry"
		}
		add(item.Id, source+" · "+when)
		model.Buffs[tutor.AuraKey(a)] = "Timed"
	}
}

func (c *Catalog) conflicts(input tutor.Input, p *pb.Player, a tutor.Aura, row *spelldata.Spell, item *pb.Consumable) bool {
	for _, action := range p.Rotation.PrepullActions {
		id := action.GetAction().GetCastSpell().GetSpellId().GetItemId()
		if id == item.Id || (item.CategoryId != 0 && c.consumables[id].GetCategoryId() == item.CategoryId) {
			return true
		}
	}
	for id, times := range input.Casts {
		if len(times) == 0 {
			continue
		}
		other := spelldata.Find(id)
		if other != spelldata.Nil && row.Category != 0 && other.Category == row.Category && times[0] < a.Prepull+row.CategoryCooldown().Seconds() {
			return true
		}
	}
	return false
}
