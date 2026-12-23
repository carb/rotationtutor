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
