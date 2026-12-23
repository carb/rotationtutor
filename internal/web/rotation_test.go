package web

import (
	"bytes"
	"context"
	"math"
	"slices"
	"testing"

	"rotationtutor/internal/coaches"
	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/forever"
	"rotationtutor/internal/tutor"
)

func TestRotationRecovery(t *testing.T) {
	catalog, err := forever.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := forever.NewEngine(catalog)
	if err != nil {
		t.Fatal(err)
	}
	service, err := tutor.NewService(combatlog.NewReader(catalog), engine, []tutor.Analyzer{coaches.DPS()})
	if err != nil {
		t.Fatal(err)
	}
	report, err := service.Analyze(context.Background(), bytes.NewReader(fixture(t, "pull.txt")), fixture(t, "rogue.json"), nil, tutor.Options{Encounter: 1, Player: "Player-1-00000001", Iterations: 300, BuffMode: "observed"})
	if err != nil {
		t.Fatal(err)
	}
	r := report.Timeline.Replay
	if r == nil || len(r.Alternatives) == 0 {
		t.Fatal("no replay corrections")
	}
	if math.Abs(report.ActualDPS-558.6) > 1 || len(report.Timeline.Raid.Casts) != 88 {
		t.Fatalf("sample %.1f DPS, %d casts", report.ActualDPS, len(report.Timeline.Raid.Casts))
	}
	if math.Abs(report.Benchmark-report.Timeline.Sim.DPS) > 1 {
		t.Fatalf("example %.2f vs mean %.2f", report.Timeline.Sim.DPS, report.Benchmark)
	}
	first := report.Timeline.Raid.Casts[0]
	if first.Power != 100 || first.MaxPower != 100 || first.MaxPoints != 0 {
		t.Fatalf("unexpected resource sample: %+v", first)
	}
	best := r.Alternatives[0]
	if best.Gain <= 0 {
		t.Fatal("no simulated improvement")
	}
	has := func(casts []tutor.TimelineCast, name string, at float64) bool {
		return slices.ContainsFunc(casts, func(c tutor.TimelineCast) bool { return c.Name == name && math.Abs(c.At-at) < 0.1 })
	}
	if !has(report.Timeline.Raid.Casts, "Death Mark", 26) || has(best.Track.Casts, "Death Mark", 26) {
		t.Fatal("Death Mark was not replaced")
	}
	// Assert actual simulated casts. An attempted cast can fail on resources or cooldown.
	for _, fix := range []struct {
		name string
		at   float64
	}{{"Blood Fury", 0}, {"Blood Fury", 120}, {"Death Mark", 22}, {"Rupture", 26}, {"Garrote", 55.2}} {
		if has(report.Timeline.Raid.Casts, fix.name, fix.at) || !has(best.Track.Casts, fix.name, fix.at) {
			t.Errorf("missing correction %s at %.1f", fix.name, fix.at)
		}
	}
	if !slices.ContainsFunc(best.Track.Casts, func(c tutor.TimelineCast) bool { return c.Name == "Rupture" && c.Points > 0 && c.MaxPoints == 5 }) {
		t.Fatal("missing simulated combo points")
	}
	t.Logf("raid %.1f, benchmark %.1f, replay %.1f, optimized %.1f (+%.1f)", report.ActualDPS, report.Benchmark, r.DPS, r.DPS+best.Gain, best.Gain)
}
