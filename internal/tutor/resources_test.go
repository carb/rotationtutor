package tutor

import "testing"

func TestRaidComboSequence(t *testing.T) {
	cast := func(at float64, id int32, name string) TimelineCast {
		return TimelineCast{At: at, Name: name, Entity: Entity{SpellID: id}, target: "boss"}
	}
	gain := func(at float64, id int32, n float64) TraceEvent {
		return TraceEvent{At: at, Entity: Entity{SpellID: id}, Result: "CP", Amount: n}
	}
	casts := []TimelineCast{
		cast(.78, 14183, "Premeditation"), cast(1.01, 11290, "Garrote"), cast(1.38, 1251940, "Potion"),
		cast(2.12, 16511, "Hemorrhage"), cast(3.25, 1325758, "Death Mark"), cast(4.32, 1329549, "Shank"), cast(5.4, 11275, "Rupture"),
	}
	events := []TraceEvent{
		gain(.778, 14183, 2), gain(1.012, 13977, 1), gain(1.02, 11290, 1), gain(2.12, 16511, 1),
		gain(3.27, 14157, 1), gain(4.34, 1329285, 2),
		{At: 4.32, Entity: Entity{SpellID: 1329549}, Result: "Energy", Amount: 25},
		{At: 5, Entity: Entity{SpellID: 27788}, Result: "Energy", Amount: 20},
	}
	rules := map[int32]ComboSource{13977: {Builders: []string{"Garrote"}}, 14157: {Random: true}, 1329285: {Builders: []string{"Shank"}}}
	annotateCasts(casts, events, rules, true)
	for i, want := range []int{2, 4, 0, 5, 0, 3, 0} {
		if casts[i].Added > 0 && casts[i].Points != want || casts[i].Added == 0 && want > 0 {
			t.Errorf("cast %d: %+v", i, casts[i])
		}
	}
	if casts[1].Added != 2 || casts[4].Spent != 5 || casts[5].Added != 2 || casts[6].Spent != 3 {
		t.Fatal(casts)
	}
	for i, e := range events {
		if e.Bonus != (i == 4 || i == 7) {
			t.Errorf("gain %d: %+v", i, e)
		}
	}
}

func TestBuilderSnapshotAndFinisherSpend(t *testing.T) {
	casts := []TimelineCast{
		{Name: "Garrote", Entity: Entity{SpellID: 11290}, Points: 3, MaxPoints: 5},
		{At: 1, Name: "Rupture", Points: 5, MaxPoints: 5, Spent: 5},
		{At: 2, Name: "Eviscerate", Points: 1, MaxPoints: 5},
	}
	events := []TraceEvent{
		{Result: "CP", Entity: Entity{SpellID: 13976}, Amount: 1},
		{Result: "CP", Entity: Entity{SpellID: 11290}, Amount: 1},
	}
	annotateCasts(casts, events, map[int32]ComboSource{13976: {Builders: []string{"Garrote"}, Random: true}}, false)
	if casts[0].Points != 5 || casts[0].Added != 2 || !events[0].Bonus || events[1].Bonus || casts[1].Spent != 5 || casts[2].Spent != 0 {
		t.Fatal(casts, events)
	}
}

func TestReplayGainsPreserveCastAttribution(t *testing.T) {
	builder := Entity{SpellID: 16511}
	track := func() TimelineTrack {
		return TimelineTrack{
			Casts: []TimelineCast{{At: 1, Name: "Hemorrhage", Entity: builder}},
			Events: []TraceEvent{
				{At: 1, Entity: builder, Result: "Hit", Amount: 300},
				{At: 1, Entity: builder, Result: "CP", Amount: 1},
				{At: 2, Entity: Entity{SpellID: 14156}, Result: "CP", Amount: 1},
				{At: 3, Result: "Energy", Amount: 20},
			},
		}
	}
	base := track()
	timeline := RotationTimeline{Sim: track(), Raid: track(), Replay: &Replay{Mismatch: true, Casts: base.Casts, Events: base.Events}}
	sources := map[int32]ComboSource{14156: {Random: true}}
	timeline.annotateResources(sources)
	if len(timeline.Sim.Events) != 4 || len(timeline.Raid.Events) != 4 {
		t.Fatal("lost hits or procs from the comparison")
	}
	check := func(casts []TimelineCast, events []TraceEvent) {
		t.Helper()
		if casts[0].Added != 1 || len(events) != 2 || events[0].Result != "CP" || events[1].Result != "Energy" || !events[0].Bonus || !events[1].Bonus {
			t.Fatalf("unexpected replay: %+v %+v", casts, events)
		}
	}
	check(timeline.Replay.Casts, timeline.Replay.Events)
	planned := RotationTimeline{Replay: &Replay{Alternatives: []Alternative{{Track: track()}}}}
	planned.annotateResources(sources)
	plan := planned.Replay.Alternatives[0].Track
	check(plan.Casts, plan.Events)
}
