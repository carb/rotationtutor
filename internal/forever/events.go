package forever

import (
	"regexp"
	"strconv"

	"rotationtutor/internal/tutor"

	pb "github.com/wowsims/forever/sim/core/proto"
)

var strikeLine = regexp.MustCompile(`^\[Target 1\] \{(OtherID: 3, Tag: 1[45]|SpellID: 16511)\} (?:\[DEBUG\] MAP: ([0-9.]+)|(Hit|Crit|Glance|Dodge|Miss|Parry)(?: for ([0-9.]+) damage)?)`)
var procLine = regexp.MustCompile(`^Aura (gained|refreshed|faded): \{SpellID: (16551|20007)\b`)
var resourceNames = map[string]string{"energy": "Energy", "mana": "Mana", "rage": "Rage", "combo points": "CP"}
var resourceLine = regexp.MustCompile(`^Gained [0-9.]+ (energy|mana|rage|combo points) from \{(SpellID|ItemID): ([0-9]+)[^}]*\} \(([0-9.]+) --> ([0-9.]+)\) of ([0-9]+) total`)

func number(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }

// Pair the debug stat snapshot with the result from the same attack.
type strikeStats map[string]float64

func (stats strikeStats) parse(track *tutor.TimelineTrack, at float64, line string) {
	row := tutor.TraceEvent{At: at}
	if m := strikeLine.FindStringSubmatch(line); m != nil {
		if m[2] != "" {
			stats[m[1]] = number(m[2])
			return
		}
		row.Name = "Melee"
		if m[1] == "SpellID: 16511" {
			row.Name = "Hemorrhage"
			row.Entity.SpellID = 16511
		}
		row.Result = m[3]
		row.Amount = number(m[4])
		row.AttackPower = stats[m[1]]
		delete(stats, m[1])
	} else if m := procLine.FindStringSubmatch(line); m != nil {
		row.Entity.SpellID = int32(number(m[2]))
		row.Name = actionName(&pb.ActionID{RawId: &pb.ActionID_SpellId{SpellId: row.Entity.SpellID}})
		row.Result = map[string]string{"gained": "Gain", "refreshed": "Refresh", "faded": "Fade"}[m[1]]
	} else if m := resourceLine.FindStringSubmatch(line); m != nil {
		id := int32(number(m[3]))
		if m[2] == "ItemID" {
			row.Entity.ItemID = id
			row.Name = actionName(&pb.ActionID{RawId: &pb.ActionID_ItemId{ItemId: id}})
		} else {
			row.Entity.SpellID = id
			row.Name = actionName(&pb.ActionID{RawId: &pb.ActionID_SpellId{SpellId: id}})
		}
		row.Power, row.MaxPower = number(m[5]), int(number(m[6]))
		row.Amount = row.Power - number(m[4])
		row.Result = resourceNames[m[1]]
	} else {
		return
	}
	track.Events = append(track.Events, row)
}
