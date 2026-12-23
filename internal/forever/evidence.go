package forever

import (
	"slices"

	"rotationtutor/internal/tutor"

	pb "github.com/wowsims/forever/sim/core/proto"
)

// Keep report-wide evidence separate from timed auras. Only effects the
// engine actually receives belong in the input audit.
func (catalog *Catalog) configureObserved(req *pb.RaidSimRequest, input tutor.Input, model *tutor.Model) {
	model.Buffs = catalog.setObservedBuffs(req, input.Auras)
	p := req.Raid.Parties[0].Players[0]
	c := p.Consumables
	raid := req.Raid.Buffs
	add := func(id int32, source string) {
		model.Inputs = append(model.Inputs, tutor.SimInput{Name: actionName(&pb.ActionID{RawId: &pb.ActionID_SpellId{SpellId: id}}), Source: source, Entity: tutor.Entity{SpellID: id}})
	}
	addItem := func(id int32, source string) {
		if id == 0 {
			return
		}
		model.Inputs = append(model.Inputs, tutor.SimInput{Name: actionName(&pb.ActionID{RawId: &pb.ActionID_ItemId{ItemId: id}}), Source: source, Entity: tutor.Entity{ItemID: id}})
	}
	if input.DamageSpells[10610] && !raid.WindfuryTotem {
		raid.WindfuryTotem = true
		add(10610, "Damage · uptime estimated")
	}
	if input.DamageSpells[15851] && c.FoodId != 12217 && !slices.Contains(c.ExtraIds, 12217) {
		c.ExtraIds = append(c.ExtraIds, 12217)
		addItem(12217, "Damage")
	}
	catalog.scheduleConsumes(req, input, model, addItem)
	if input.Options.BuffMode == "raid" {
		for _, id := range input.RaidHints {
			// Don't replace measured partial uptime with a permanent aura.
			if slices.ContainsFunc(input.Auras, func(a tutor.Aura) bool {
				return a.Side == "Player buff" && catalog.buffs[a.ID].field == catalog.buffs[id].field
			}) {
				continue
			}
			if catalog.buffs[id].apply(raid, req.Raid.Parties[0].Buffs, p.Buffs) {
				add(id, "Inferred · roster + report")
			}
		}
		// All ranks share the same Well Fed spell. Assume the level-60
		// 40 AP food only in estimate mode, never override an explicit food.
		for _, a := range input.Auras {
			if a.Side == "Player buff" && a.ID == 1249519 && a.Coverage >= 0.9 && (a.Prepull == 0 || a.Coverage == 1) && c.FoodId == 0 {
				c.FoodId = 13934
				model.Buffs[tutor.AuraKey(a)] = "Estimated · 40 AP"
			}
		}
	}
	mh, oh := inferPoisons(input, c)
	addItem(c.MhWeaponImbueId, "MH · "+mh)
	addItem(c.OhWeaponImbueId, "OH · "+oh)
	addItem(c.MhImbueId, "MH · stone/oil")
	addItem(c.OhImbueId, "OH · stone/oil")
	addItem(c.OffensivePotId, "Potion")
	addItem(c.ConjuredId, "Conjured")
}

func inferPoisons(input tutor.Input, c *pb.ConsumesSpec) (string, string) {
	mh, oh := "Setting", "Setting"
	var ids []int32
	for _, id := range []int32{11354, 25349, 11337} {
		if input.DamageSpells[id] {
			ids = append(ids, id)
		}
	}
	item := map[int32]int32{11354: 8985, 25349: 20844, 11337: 8928}
	if len(ids) == 2 {
		if input.PoisonHands[ids[0]] < input.PoisonHands[ids[1]] {
			ids[0], ids[1] = ids[1], ids[0]
		}
		if c.MhWeaponImbueId == item[ids[1]] || c.OhWeaponImbueId == item[ids[0]] {
			ids[0], ids[1] = ids[1], ids[0]
		}
		if c.MhWeaponImbueId == 0 && c.OhWeaponImbueId != item[ids[0]] {
			c.MhWeaponImbueId = item[ids[0]]
			mh = "Inferred"
		}
		if c.OhWeaponImbueId == 0 && c.MhWeaponImbueId != item[ids[1]] {
			c.OhWeaponImbueId = item[ids[1]]
			oh = "Inferred"
		}
	} else if len(ids) == 1 && c.MhWeaponImbueId != item[ids[0]] && c.OhWeaponImbueId != item[ids[0]] {
		id := ids[0]
		if input.PoisonHands[id] > 0 && c.MhWeaponImbueId == 0 {
			c.MhWeaponImbueId = item[id]
			mh = "Inferred"
		}
		if input.PoisonHands[id] < 0 && c.OhWeaponImbueId == 0 {
			c.OhWeaponImbueId = item[id]
			oh = "Inferred"
		}
	}
	return mh, oh
}
