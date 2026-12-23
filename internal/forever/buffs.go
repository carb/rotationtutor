package forever

import (
	"rotationtutor/internal/tutor"
	"slices"

	pb "github.com/wowsims/forever/sim/core/proto"
)

// Only model specifically identified auras. A permanent sim toggle is a rough
// match for sustained coverage, and variant raid buffs may share the same ID.
func setObservedBuffs(request *pb.RaidSimRequest, auras []tutor.Aura) map[string]string {
	raid := &pb.RaidBuffs{}
	individual := &pb.IndividualBuffs{}
	debuffs := &pb.Debuffs{}
	modeled := make(map[string]string)
	consumes := request.Raid.Parties[0].Players[0].Consumables
	// Item IDs corresponding to observed persistent consumable spell IDs.
	extras := map[int32]int32{16323: 12451, 17038: 12820, 17538: 13452, 17539: 13454, 25804: 21151}
	for _, aura := range auras {
		// Gift often lands several seconds after pull on the first tank proc.
		if aura.Coverage < 0.90 && !(aura.Side == "Target debuff" && aura.ID == 11374 && aura.Coverage >= 0.8) {
			continue
		}
		switch aura.Side {
		case "Player buff":
			if item, ok := extras[aura.ID]; ok && consumes != nil {
				if !slices.Contains(consumes.ExtraIds, item) && !slices.Contains(consumes.ElixirIds, item) && consumes.FoodId != item {
					consumes.ExtraIds = append(consumes.ExtraIds, item)
				}
				modeled[tutor.AuraKey(aura)] = "Modeled"
				continue
			}
			if !applyBuff(raid, individual, aura.ID) {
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
	request.Raid.Parties[0].Buffs = &pb.PartyBuffs{}
	request.Raid.Parties[0].Players[0].Buffs = individual
	return modeled
}

func applyBuff(raid *pb.RaidBuffs, individual *pb.IndividualBuffs, id int32) bool {
	switch buffKey(id) {
	case 21850:
		raid.MarkOfTheWild = true
	case 10442:
		raid.StrengthOfEarthTotem = max(raid.StrengthOfEarthTotem, 1)
		if id == 25362 {
			raid.StrengthOfEarthTotem = 2
		}
	case 10627:
		raid.GraceOfAirTotem = max(raid.GraceOfAirTotem, 1)
		if id == 25360 {
			raid.GraceOfAirTotem = 2
		}
	case 11551:
		raid.BattleShout = max(raid.BattleShout, 1)
		if id == 25289 {
			raid.BattleShout = 2
		}
	case 20906:
		raid.TrueshotAura = true
	case 10610:
		raid.WindfuryTotem = true
	case 24932:
		raid.LeaderOfThePack = true
	case 20217:
		individual.GreaterBlessingOfKings = true
	case 19838:
		individual.GreaterBlessingOfMight = max(individual.GreaterBlessingOfMight, 1)
		if id == 25291 || id == 25916 {
			individual.GreaterBlessingOfMight = 2
		}
	default:
		return false
	}
	return true
}

// Sim switches cover multiple spell ranks and, for totems, separate
// placement and aura IDs. A measured rank takes priority over estimates.
func buffKey(id int32) int32 {
	switch id {
	case 9885:
		return 21850
	case 10441, 25362:
		return 10442
	case 10626, 25360:
		return 10627
	case 10614:
		return 10610
	case 25898:
		return 20217
	case 25782, 25291, 25916:
		return 19838
	case 25289:
		return 11551
	}
	return id
}
