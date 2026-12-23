package wcl

import "strings"

type talent struct{ ID, Rank int }

// Forever 1.60.1.71309 TraitNodeEntry IDs in the pinned WoWSims Rogue tree order.
// Join TraitDefinitionID from https://wago.tools/db2/TraitNodeEntry/csv?build=1.60.1.71309
// to definitionId in ui/sim/talents/trees/rogue.json.
var rogueTrees = [][]int{
	// Assassination
	{130471, 130452, 130451, 130450, 130446, 130468, 130449, 130447, 130445, 130443, 130444, 130442, 141295, 130441, 130440, 130439, 130438},
	// Combat
	{130437, 130470, 140697, 130448, 130467, 130466, 130461, 130465, 130464, 130488, 130462, 133482, 130455, 130459, 141297, 130457, 130456, 130469, 130453},
	// Subtlety
	{130480, 130490, 130489, 130474, 130485, 130478, 130486, 130484, 130472, 130481, 130482, 130483, 137865, 130476, 130475, 130477, 130479, 137864},
}

// Avoid silently importing a partial build when the game changes a node.
func talentString(entries []talent) string {
	if len(entries) == 0 {
		return ""
	}
	ranks := make(map[int]int, len(entries))
	for _, entry := range entries {
		if entry.Rank < 0 || entry.Rank > 5 {
			return ""
		}
		ranks[entry.ID] = entry.Rank
	}
	var trees []string
	for _, tree := range rogueTrees {
		var points strings.Builder
		for _, id := range tree {
			points.WriteByte('0' + byte(ranks[id]))
			delete(ranks, id)
		}
		trees = append(trees, strings.TrimRight(points.String(), "0"))
	}
	if len(ranks) > 0 {
		return ""
	}
	return strings.Join(trees, "-")
}
