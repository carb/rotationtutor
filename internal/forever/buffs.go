package forever

import (
	"fmt"

	"rotationtutor/internal/tutor"

	pb "github.com/wowsims/forever/sim/core/proto"
	manifest "github.com/wowsims/forever/tools/database/buffmanifest"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Only model specifically identified auras. A permanent sim toggle is a rough
// match for sustained coverage, and variant raid buffs may share the same ID.
func (catalog *Catalog) setObservedBuffs(request *pb.RaidSimRequest, auras []tutor.Aura) map[string]string {
	raid := &pb.RaidBuffs{}
	party := &pb.PartyBuffs{}
	individual := &pb.IndividualBuffs{}
	debuffs := &pb.Debuffs{}
	modeled := make(map[string]string)
	player := request.Raid.Parties[0].Players[0]
	for _, aura := range auras {
		if aura.Side == "Player buff" && aura.Prepull < 0 && aura.Coverage < 1 {
			if catalog.expiringBuff(player, raid, party, individual, aura) {
				modeled[tutor.AuraKey(aura)] = "Timed"
			}
			continue
		}
		// Gift often lands several seconds after pull on the first tank proc.
		if aura.Coverage < 0.90 && !(aura.Side == "Target debuff" && aura.ID == 11374 && aura.Coverage >= 0.8) {
			continue
		}
		switch aura.Side {
		case "Player buff":
			if catalog.persistent(player, aura) {
				modeled[tutor.AuraKey(aura)] = "Modeled"
				continue
			}
			if !catalog.buffs[aura.ID].apply(raid, party, individual) {
				continue
			}
		case "Target debuff":
			switch aura.ID {
			case 11717:
				debuffs.CurseOfRecklessness = true
			case 9907, 17392:
				debuffs.FaerieFire = true
			case 11597:
				debuffs.SunderArmor = true
			case 11198:
				debuffs.ExposeArmor = true
			case 11374:
				debuffs.GiftOfArthas = true
			case 1311680:
				debuffs.CurseOfElements = true
			default:
				continue
			}
		default:
			continue
		}
		modeled[tutor.AuraKey(aura)] = "Modeled"
	}
	request.Raid.Buffs = raid
	request.Raid.Debuffs = debuffs
	request.Raid.Parties[0].Buffs = party
	request.Raid.Parties[0].Players[0].Buffs = individual
	return modeled
}

// The same WoWSims manifest generates the protobuf settings and the engine's
// buff drivers. Do not turn counts, gear bonuses or cooldowns into toggles.
type buffSetting struct {
	scope        manifest.BuffScope
	field        protoreflect.Name
	rank         int32
	externalAura int32
}

func indexBuffs() map[int32]buffSetting {
	out := map[int32]buffSetting{}
	for _, row := range manifest.All() {
		if row.Scope == manifest.ScopeDebuff || row.Kind == manifest.KindExternalCD || row.Kind == manifest.KindItemCount || row.Kind == manifest.KindFlag {
			continue
		}
		setting := buffSetting{scope: row.Scope, field: protoreflect.Name(row.Field), rank: 1}
		if row.Kind == manifest.KindPlain && !row.Driver && row.CastID == 0 {
			setting.externalAura = row.SpellID
		}
		if row.ProtoType() == manifest.ProtoInt32 && len(row.Ranks) == 0 && row.Field != "battle_shout" {
			continue
		}
		for _, id := range []int32{row.SpellID, row.CastID} {
			if id != 0 {
				out[id] = setting
			}
		}
		for i, r := range row.Ranks {
			setting.rank = int32(i + 1)
			if setting.externalAura != 0 {
				setting.externalAura = r.SpellID
			}
			out[r.SpellID] = setting
			if r.CastID != 0 {
				out[r.CastID] = setting
			}
		}
	}
	// Group and single-target equivalents, plus combat log proc identifiers.
	for alias, id := range map[int32]int32{21850: 9885, 21564: 10938, 23028: 10157, 27683: 10958, 10610: 10612, 20217: 25898, 19838: 25782, 25291: 25916} {
		out[alias] = out[id]
	}
	shout := out[11551]
	shout.rank = 2
	out[25289] = shout
	return out
}

func (b buffSetting) apply(raid *pb.RaidBuffs, party *pb.PartyBuffs, individual *pb.IndividualBuffs) bool {
	if b.field == "" {
		return false
	}
	var msg protoreflect.Message
	switch b.scope {
	case manifest.ScopeRaid:
		msg = raid.ProtoReflect()
	case manifest.ScopeParty:
		msg = party.ProtoReflect()
	case manifest.ScopeIndividual:
		msg = individual.ProtoReflect()
	default:
		return false
	}
	field := msg.Descriptor().Fields().ByName(b.field)
	if field == nil {
		return false
	}
	switch field.Kind() {
	case protoreflect.BoolKind:
		msg.Set(field, protoreflect.ValueOfBool(true))
	case protoreflect.Int32Kind:
		msg.Set(field, protoreflect.ValueOfInt32(max(b.rank, int32(msg.Get(field).Int()))))
	case protoreflect.EnumKind:
		if msg.Get(field).Enum() == 0 {
			msg.Set(field, protoreflect.ValueOfEnum(pb.TristateEffect_TristateEffectRegular.Number()))
		}
	default:
		return false
	}
	return true
}

// WoWSims applies plain external buffs and stat consumables at reset. Remove
// them at the first APL decision at or after the observed end. Procs, totems
// and other drivers own their refresh schedule and cannot use this path.
const expiryNote = "RotationTutor: aura expiry"

func (c *Catalog) expiringBuff(p *pb.Player, raid *pb.RaidBuffs, party *pb.PartyBuffs, individual *pb.IndividualBuffs, a tutor.Aura) bool {
	if p.Rotation == nil || len(a.Windows) != 1 || a.Windows[0].Start != 0 {
		return false
	}
	var id *pb.ActionID
	if item := c.byBuff[a.ID]; item != nil && len(item.ItemEffects) == 1 && item.ItemEffects[0].BuffId == a.ID && c.addPersistent(p, item) {
		id = &pb.ActionID{RawId: &pb.ActionID_ItemId{ItemId: item.Id}}
	} else if b := c.buffs[a.ID]; b.externalAura != 0 && b.apply(raid, party, individual) {
		id = &pb.ActionID{RawId: &pb.ActionID_SpellId{SpellId: b.externalAura}, Tag: -1}
	} else {
		return false
	}
	cancel := &pb.APLAction{Action: &pb.APLAction_CancelAura{CancelAura: &pb.APLActionCancelAura{AuraId: id}}}
	schedule := &pb.APLActionSchedule{Schedule: fmt.Sprintf("%.3fs", a.Windows[0].End), InnerAction: cancel}
	entry := &pb.APLListItem{Notes: expiryNote, Action: &pb.APLAction{Action: &pb.APLAction_Schedule{Schedule: schedule}}}
	p.Rotation.PriorityList = append([]*pb.APLListItem{entry}, p.Rotation.PriorityList...)
	return true
}
