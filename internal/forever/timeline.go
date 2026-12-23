package forever

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"sort"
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
var timelineResource = regexp.MustCompile(`^(?:Spent|Gained) [0-9.]+ (energy|mana|rage|combo points) from .* --> ([0-9.]+)\) of ([0-9]+) total`)
var timelineDamage = regexp.MustCompile(`^\[Target 1\].* for ([0-9.]+) damage \(SpellSchool:`)

func parseTimeline(log string, duration float64) tutor.TimelineTrack {
	track := tutor.NewTimelineTrack(duration)
	stats := strikeStats{}
	if duration <= 0 {
		return track
	}
	var damage float64
	var power, maximum, points int
	var resource string
	// The rogue starts with zero points, before any pre-pull builders.
	maxPoints := 5
	for line := range strings.SplitSeq(log, "\n") {
		match := timelineLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		at, err := strconv.ParseFloat(match[1], 64)
		if err == nil && at <= duration {
			stats.parse(&track, at, match[2])
		}
		if res := timelineResource.FindStringSubmatch(match[2]); res != nil {
			value, _ := strconv.ParseFloat(res[2], 64)
			capacity, _ := strconv.Atoi(res[3])
			if res[1] != "combo points" {
				resource = resourceNames[res[1]]
				if at >= 0 && at <= duration && capacity > 0 {
					track.Pool = append(track.Pool, tutor.ResourceSample{At: at, Resource: resource, Power: value, MaxPower: capacity})
				}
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
		track.Casts = append(track.Casts, tutor.TimelineCast{At: at, Name: actionName(id), Resource: resource, Power: power, MaxPower: maximum, Points: points, MaxPoints: maxPoints,
			Entity: tutor.Entity{SpellID: id.GetSpellId(), ItemID: id.GetItemId()}})
	}
	track.DPS = damage / duration
	return track
}

// For below-median pulls show a typical run. Otherwise show the lower
// median of the strictly better runs. Fall back to P90 when none beat it.
func referenceSeeds(values []float64, logDPS float64) (int, int) {
	order := make([]int, len(values))
	var mean float64
	for i, v := range values {
		order[i] = i
		mean += v / float64(len(values))
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(values[a], values[b]) })
	representative := 0
	for i, v := range values {
		if math.Abs(v-mean) < math.Abs(values[representative]-mean) {
			representative = i
		}
	}
	first := sort.Search(len(order), func(i int) bool { return values[order[i]] > logDPS })
	rank := (len(order) - 1) / 2
	if first > rank {
		rank = first + (len(order)-first-1)/2
	}
	if first == len(order) {
		rank = (len(order) - 1) * 9 / 10
	}
	return representative, order[rank]
}
