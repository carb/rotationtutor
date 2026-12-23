package forever

import (
	"regexp"
	"strconv"
	"strings"

	"rotationtutor/internal/tutor"

	pb "github.com/wowsims/forever/sim/core/proto"
)

const timelinePlayer = "RotationTutor"

// The simulator's debug trace records completed casts and damage separately.
// Only the player's events on the single benchmark target feed its DPS.
var timelineLine = regexp.MustCompile(`^\[(-?[0-9.]+)\] \[RotationTutor \(#1\)\] (.+)$`)
var timelineAction = regexp.MustCompile(`^Completed cast \{(SpellID|ItemID): ([0-9]+)[^}]*\}`)
var timelineResource = regexp.MustCompile(`^(?:Spent|Gained) [0-9.]+ (energy|combo points) from .* --> ([0-9.]+)\) of ([0-9]+) total`)
var timelineDamage = regexp.MustCompile(`^\[Target 1\].* for ([0-9.]+) damage \(SpellSchool:`)

func parseTimeline(log string, duration float64) tutor.TimelineTrack {
	track := tutor.NewTimelineTrack(duration)
	if duration <= 0 {
		return track
	}
	var damage float64
	var power, maximum, points int
	// The rogue starts with zero points, before any pre-pull builders.
	maxPoints := 5
	for line := range strings.SplitSeq(log, "\n") {
		match := timelineLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		at, err := strconv.ParseFloat(match[1], 64)
		if res := timelineResource.FindStringSubmatch(match[2]); res != nil {
			value, _ := strconv.ParseFloat(res[2], 64)
			capacity, _ := strconv.Atoi(res[3])
			if res[1] == "energy" {
				power, maximum = int(value), capacity
			} else {
				points, maxPoints = int(value), capacity
			}
			continue
		}
		if err != nil || at < 0 || at > duration {
			continue
		}
		if hit := timelineDamage.FindStringSubmatch(match[2]); hit != nil {
			amount, _ := strconv.ParseFloat(hit[1], 64)
			damage += amount
			track.AddDamage(at, amount)
			continue
		}
		cast := timelineAction.FindStringSubmatch(match[2])
		if cast == nil {
			continue
		}
		value, _ := strconv.ParseInt(cast[2], 10, 32)
		id := &pb.ActionID{RawId: &pb.ActionID_SpellId{SpellId: int32(value)}}
		if cast[1] == "ItemID" {
			id.RawId = &pb.ActionID_ItemId{ItemId: int32(value)}
		}
		track.Casts = append(track.Casts, tutor.TimelineCast{At: at, Name: actionName(id), Resource: "Energy", Power: power, MaxPower: maximum, Points: points, MaxPoints: maxPoints,
			Entity: tutor.Entity{SpellID: id.GetSpellId(), ItemID: id.GetItemId()}})
	}
	track.DPS = damage / duration
	return track
}
