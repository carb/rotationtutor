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
		if aura.Coverage < 0.90 {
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
			switch aura.ID {
			case 9885, 21850:
				raid.MarkOfTheWild = true
			case 10441:
				raid.StrengthOfEarthTotem = max(raid.StrengthOfEarthTotem, 1)
			case 25362:
				raid.StrengthOfEarthTotem = 2
			case 10626:
				raid.GraceOfAirTotem = max(raid.GraceOfAirTotem, 1)
			case 25360:
				raid.GraceOfAirTotem = 2
			case 11551:
				raid.BattleShout = max(raid.BattleShout, 1)
			case 25289:
				raid.BattleShout = 2
			case 24932:
				raid.LeaderOfThePack = true
			case 20217, 25898:
				individual.GreaterBlessingOfKings = true
			case 25291, 25782:
				individual.GreaterBlessingOfMight = max(individual.GreaterBlessingOfMight, 1)
			case 25916:
				individual.GreaterBlessingOfMight = 2
			default:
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
