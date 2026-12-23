package forever

import (
	"slices"
	"testing"
)

func TestReferenceSeeds(t *testing.T) {
	values := []float64{120, 90, 130, 110, 100, 140, 80}
	for _, tc := range []struct{ logged, want float64 }{{5, 110}, {110, 130}, {120, 130}, {135, 140}, {140, 130}, {300, 130}} {
		mean, example := referenceSeeds(values, tc.logged)
		if values[mean] != 110 || values[example] != tc.want {
			t.Errorf("logged %v, got %v and %v", tc.logged, values[mean], values[example])
		}
	}
	ties := []float64{100, 100, 150, 100, 110}
	_, example := referenceSeeds(ties, 100)
	if ties[example] != 110 || !slices.Equal(ties, []float64{100, 100, 150, 100, 110}) {
		t.Fatal(ties, example)
	}
}

func TestTraceDetails(t *testing.T) {
	trace := parseTimeline(`[0.50] [RotationTutor (#1)] [Target 1] {OtherID: 3, Tag: 14} [DEBUG] MAP: 1250.0, RAP: 123.0
[0.50] [RotationTutor (#1)] [Target 1] {OtherID: 3, Tag: 14} Dodge (SpellSchool: 1).
[1.20] [RotationTutor (#1)] [Target 1] {SpellID: 16511} Crit for 1010.50 damage (SpellSchool: 1).
[1.20] [RotationTutor (#1)] Gained 2 combo points from {SpellID: 1329285} (4 --> 5) of 5 total.
[2.00] [RotationTutor (#1)] Aura gained: {SpellID: 20007, Tag: 15}
[2.00] [RotationTutor (#1)] Gained 20.000 energy from {SpellID: 27788} (95.500 --> 105.000) of 105 total.`, 3)
	e := trace.Events
	if len(e) != 5 || e[0].Result != "Dodge" || e[0].AttackPower != 1250 || e[1].Amount != 1010.5 || e[1].AttackPower != 0 || e[2].Amount != 1 || e[3].Entity.SpellID != 20007 || e[3].Name != "Holy Strength" || e[4].Amount != 9.5 || trace.Damage[0] != 1010.5 {
		t.Fatal(trace)
	}
}

func TestResourceSamplesAndGains(t *testing.T) {
	track := parseTimeline(`[-1.00] [RotationTutor (#1)] Gained 5 combo points from {SpellID: 14183} (0 --> 5) of 5 total.
[0.00] [RotationTutor (#1)] Gained 10.000 energy from {OtherID: 1} (70.000 --> 80.000) of 105 total.
[0.00] [RotationTutor (#1)] Completed cast {SpellID: 1325758}
[0.00] [RotationTutor (#1)] Spent 5 combo points from {SpellID: 1325758} (5 --> 0) of 5 total.
[0.00] [RotationTutor (#1)] Gained 1 combo points from {SpellID: 14156} (0 --> 1) of 5 total.
[1.00] [RotationTutor (#1)] Completed cast {SpellID: 16511}
[1.20] [RotationTutor (#1)] Gained 125.000 mana from {SpellID: 100} (950.000 --> 1000.000) of 1000 total.
[1.50] [RotationTutor (#1)] Gained 5.000 rage from {SpellID: 101} (5.000 --> 10.000) of 100 total.`, 2)
	if len(track.Casts) != 2 || track.Casts[0].Points != 5 || track.Casts[0].Spent != 5 || track.Casts[1].Points != 1 || track.Casts[0].Power != 80 {
		t.Fatal(track.Casts)
	}
	if len(track.Events) != 4 || track.Events[2].Power != 1000 || track.Events[3].Power != 10 {
		t.Fatal(track.Events)
	}
	if len(track.Events) != 4 || track.Events[1].Entity.SpellID != 14156 || track.Events[2].Amount != 50 || track.Events[3].Result != "Rage" {
		t.Fatal(track.Events)
	}
}

func TestComboSourceRanks(t *testing.T) {
	for _, tc := range []struct {
		rank, boot int
		random     bool
	}{{2, 4, true}, {3, 5, false}} {
		sources := comboSources(map[int32]int{13976: tc.rank, 1329286: tc.boot})
		for _, id := range []int32{13976, 13977, 1329286, 1329285} {
			if sources[id].Random != tc.random {
				t.Errorf("%d at %+v: %+v", id, tc, sources[id])
			}
		}
		if !sources[14157].Random || !sources[14156].Random {
			t.Fatal("Ruthlessness must remain visible")
		}
	}
}

func TestProcParents(t *testing.T) {
	parents := procParents(map[int32]int{14156: 3, 14179: 1, 13976: 2, 1329286: 5, 399956: 1})
	if len(parents) != 4 || parents[14157] != 14156 || parents[14181] != 14179 || parents[13977] != 13976 || parents[1329285] != 1329286 {
		t.Fatalf("expected only learned passive procs, got %v", parents)
	}
}
