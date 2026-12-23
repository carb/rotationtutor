package forever

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"rotationtutor/internal/tutor"

	pb "github.com/wowsims/forever/sim/core/proto"
	"google.golang.org/protobuf/proto"
)

// Expire attempts so a blocked finisher cannot consume resources many seconds later.
func scheduled(c tutor.TimelineCast) *pb.APLListItem {
	id := &pb.ActionID{RawId: &pb.ActionID_SpellId{SpellId: c.Entity.SpellID}}
	if c.Entity.ItemID != 0 {
		id.RawId = &pb.ActionID_ItemId{ItemId: c.Entity.ItemID}
	}
	cast := &pb.APLAction{Action: &pb.APLAction_CastSpell{CastSpell: &pb.APLActionCastSpell{SpellId: id}}}
	expires := c.At + 0.75
	if c.Name == tutor.BloodFury.Name {
		expires = c.At + 2
	}
	expiry := &pb.APLValueCompare{
		Op:  pb.APLValueCompare_OpLt,
		Lhs: &pb.APLValue{Value: &pb.APLValue_CurrentTime{CurrentTime: &pb.APLValueCurrentTime{}}},
		Rhs: &pb.APLValue{Value: &pb.APLValue_Const{Const: &pb.APLValueConst{Val: fmt.Sprintf("%.3fs", expires)}}},
	}
	return &pb.APLListItem{Action: &pb.APLAction{
		Condition: &pb.APLValue{Value: &pb.APLValue_Cmp{Cmp: expiry}},
		Action:    &pb.APLAction_Schedule{Schedule: &pb.APLActionSchedule{Schedule: fmt.Sprintf("%.3fs", c.At), InnerAction: cast}},
	}}
}

type edit struct {
	start, end int
	insert     []tutor.TimelineCast
}

func (e edit) apply(casts []tutor.TimelineCast) []tutor.TimelineCast {
	out := slices.Replace(slices.Clone(casts), e.start, e.end, e.insert...)
	slices.SortStableFunc(out, func(a, b tutor.TimelineCast) int { return cmp.Compare(a.At, b.At) })
	return out
}

// Sample across the pull, including the opener. A short reference segment
// also tests interacting changes which may have little value in isolation.
func candidates(casts, reference []tutor.TimelineCast, until float64) []edit {
	var edits []edit
	for i := 0; i < len(casts); i += max(1, (len(casts)+4)/5) {
		c := casts[i]
		if c.At >= until {
			break
		}
		edits = append(edits, edit{i, i + 1, nil})
		for _, shift := range []float64{-1, 1} {
			moved := c
			moved.At += shift
			if moved.At >= 0 && moved.At < until {
				edits = append(edits, edit{i, i + 1, []tutor.TimelineCast{moved}})
			}
		}
		if i+1 < len(casts) && casts[i+1].At < until && c.Entity != casts[i+1].Entity {
			a, b := c, casts[i+1]
			a.At, b.At = b.At, a.At
			edits = append(edits, edit{i, i + 2, []tutor.TimelineCast{b, a}})
		}
		from := max(0.0, c.At-2)
		if i == 0 && c.At < 6 {
			from = 0
		}
		to := min(from+6, until)
		var segment []tutor.TimelineCast
		for _, v := range reference {
			if v.At >= from && v.At < to {
				segment = append(segment, v)
			}
		}
		if len(segment) == 0 {
			continue
		}
		left, right := i, i+1
		for left > 0 && casts[left-1].At >= from {
			left--
		}
		for right < len(casts) && casts[right].At < to {
			right++
		}
		// A reference cast just inside the cut can be the same use as
		// the logged cast just outside it. Move that use instead of duplicating it.
		last := segment[len(segment)-1]
		if right < len(casts) && casts[right].Entity == last.Entity && casts[right].At-last.At <= 1.5 {
			right++
		}
		if left > 0 && casts[left-1].Entity == segment[0].Entity && segment[0].At-casts[left-1].At <= 1.5 {
			left--
		}
		edits = append(edits, edit{left, right, segment})
		for _, v := range segment {
			if v.Entity == c.Entity {
				continue
			}
			edits = append(edits, edit{i, i, []tutor.TimelineCast{v}})
			v.At = c.At
			edits = append(edits, edit{i, i + 1, []tutor.TimelineCast{v}})
			break
		}
	}
	return edits
}

func replay(ctx context.Context, req *pb.RaidSimRequest, input tutor.Input, benchmark tutor.Comparison) *tutor.Replay {
	casts := slices.Clone(input.Raid.Casts)
	if len(casts) == 0 || len(casts) > 600 {
		return nil
	}
	// Combat logs can identify an item by its effect spell.
	ids := map[int32]tutor.Entity{}
	for _, a := range benchmark.Actions {
		for _, id := range a.LogIDs {
			ids[id] = tutor.Entity{ItemID: a.ItemID}
		}
	}
	for i, c := range casts {
		if item, ok := ids[c.Entity.SpellID]; ok {
			casts[i].Entity = item
		}
	}
	request := proto.CloneOf(req)
	rotation := request.Raid.Parties[0].Players[0].Rotation
	rotation.Type = pb.APLRotation_TypeAPL
	// The preset spends Premeditation before pull even when it was logged
	// in combat. Reconstruct Stealth for an observed Garrote opener.
	if input.FromReport {
		for _, v := range rotation.ValueVariables {
			if v.Name == "Start In Stealth" && v.Value.GetConst() != nil && slices.ContainsFunc(input.Raid.Casts, func(c tutor.TimelineCast) bool { return c.At < 3 && tutor.Garrote.Matches(c.Entity.SpellID, c.Name) }) {
				v.Value.GetConst().Val = "true"
			}
		}
		if times := input.Casts[14183]; len(times) > 0 && times[0] < 3 {
			rotation.PrepullActions = slices.DeleteFunc(rotation.PrepullActions, func(a *pb.APLPrepullAction) bool {
				return a.GetAction().GetCastSpell().GetSpellId().GetSpellId() == 14183
			})
		}
	}
	var expiries []*pb.APLListItem
	for _, entry := range rotation.PriorityList {
		if entry.Notes == expiryNote && entry.GetAction().GetSchedule().GetInnerAction().GetCancelAura() != nil {
			expiries = append(expiries, entry)
		}
	}
	simulate := func(plan []tutor.TimelineCast, trials int32, seed int64, trace bool) (tutor.Comparison, error) {
		rotation.PriorityList = slices.Clone(expiries)
		for _, c := range plan {
			rotation.PriorityList = append(rotation.PriorityList, scheduled(c))
		}
		request.SimOptions.Iterations = trials
		request.SimOptions.RandomSeed = seed
		return run(ctx, request, trace)
	}
	const trials = 160
	base, err := simulate(casts, trials, 29741, true)
	if err != nil || len(base.FirstIteration.Casts) == 0 {
		return nil
	}
	result := &tutor.Replay{Spread: base.Spread, DPS: base.DPS, Iterations: trials, Casts: base.FirstIteration.Casts, Pool: base.FirstIteration.Pool, Events: base.FirstIteration.Events, Schedule: casts}
	// A recorded fight is one realization. Compare to the spread of
	// individual replays, not the standard error of the simulated mean.
	if input.FromReport && math.Abs(input.Raid.DPS-base.DPS) > 3*base.Spread {
		result.Mismatch = true
		return result
	}
	type candidate struct {
		plan   []tutor.TimelineCast
		score  float64
		change edit
	}
	var ranked []candidate
	for _, change := range candidates(casts, benchmark.FirstIteration.Casts, input.ActiveUntil) {
		if ctx.Err() != nil {
			return nil
		}
		plan := change.apply(casts)
		if len(plan) == 0 {
			continue
		}
		screen, err := simulate(plan, 16, 8731, false)
		if err == nil {
			ranked = append(ranked, candidate{plan, screen.DPS, change})
		}
	}
	slices.SortFunc(ranked, func(a, b candidate) int { return cmp.Compare(b.score, a.score) })
	// Combine independent edits in reverse index order, then score the entire schedule.
	baseline, err := simulate(casts, 16, 8731, false)
	if err != nil {
		return nil
	}
	var selected []edit
	for _, option := range ranked {
		if option.score <= baseline.DPS {
			break
		}
		e := option.change
		if slices.ContainsFunc(selected, func(other edit) bool { return e.start <= other.end && other.start <= e.end }) {
			continue
		}
		selected = append(selected, e)
	}
	if len(selected) > 1 {
		slices.SortFunc(selected, func(a, b edit) int { return cmp.Compare(b.start, a.start) })
		combined := slices.Clone(casts)
		for _, e := range selected {
			combined = slices.Replace(combined, e.start, e.end, e.insert...)
		}
		slices.SortStableFunc(combined, func(a, b tutor.TimelineCast) int { return cmp.Compare(a.At, b.At) })
		ranked = slices.Insert(ranked, 0, candidate{plan: combined})
	}
	// Re-evaluate finalists on a fresh common seed. Keep the gain for the
	// complete plan, never a sum of independent estimates.
	finalists := ranked[:min(len(ranked), 7)]
	for _, plan := range roguePlans(casts, input, benchmark) {
		finalists = append(finalists, candidate{plan: plan})
	}
	for _, choice := range finalists {
		test, err := simulate(choice.plan, trials, 29741, true)
		if err != nil {
			continue
		}
		gain := test.DPS - base.DPS
		noise := math.Hypot(base.Spread, test.Spread) / math.Sqrt(trials)
		if gain <= 2*noise || slices.Equal(test.FirstIteration.Casts, result.Casts) {
			continue
		}
		duplicate := slices.ContainsFunc(result.Alternatives, func(a tutor.Alternative) bool { return slices.Equal(a.Track.Casts, test.FirstIteration.Casts) })
		if !duplicate {
			result.Alternatives = append(result.Alternatives, tutor.Alternative{Gain: gain, Track: test.FirstIteration, Schedule: choice.plan})
		}
	}
	slices.SortFunc(result.Alternatives, func(a, b tutor.Alternative) int { return cmp.Compare(b.Gain, a.Gain) })
	result.Alternatives = result.Alternatives[:min(3, len(result.Alternatives))]
	return result
}
