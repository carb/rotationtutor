package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"rotationtutor/internal/coaches"
	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/effects"
	"rotationtutor/internal/forever"
	"rotationtutor/internal/tutor"
	"rotationtutor/internal/wcl"

	"go.uber.org/fx"
)

type fakeSimulator struct {
	calls int
	input tutor.Input
}

func (s *fakeSimulator) Compare(_ context.Context, input tutor.Input) (tutor.Model, error) {
	s.calls++
	s.input = input
	return tutor.Model{
		Baseline: tutor.Comparison{DPS: 1000, Iterations: 100, Actions: []tutor.Sample{{Name: "Death Mark", Casts: 5, DPS: 150, Uptime: 25}}},
		Without:  map[string]float64{"Death Mark": 800},
	}, nil
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestHTTPWorkflowWithFx(t *testing.T) {
	engine := &fakeSimulator{}
	var handler *Handler
	app := fx.New(fx.NopLogger,
		fx.Supply(fx.Annotate(engine, fx.As(new(tutor.Simulator)))),
		fx.Provide(combatlog.NewReader, fx.Annotate(forever.NewCatalog, fx.As(fx.Self()), fx.As(new(effects.Durations))), NewHandler, fx.Annotate(wcl.NewClient, fx.As(new(Importer))),
			fx.Annotate(tutor.NewService, fx.ParamTags("", "", `group:"tutors"`)),
			fx.Annotate(coaches.DPS, fx.ResultTags(`group:"tutors"`)),
			fx.Annotate(coaches.Rotation, fx.ResultTags(`group:"tutors"`)),
			fx.Annotate(coaches.Cooldowns, fx.ResultTags(`group:"tutors"`)),
			fx.Annotate(coaches.Execution, fx.ResultTags(`group:"tutors"`)),
		),
		fx.Populate(&handler),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}

	log := fixture(t, "sparse.txt")
	var packed bytes.Buffer
	compressed := gzip.NewWriter(&packed)
	if _, err := compressed.Write(log); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "http://localhost:8765/api/encounters", &packed))
	var pulls []combatlog.Encounter
	if err := json.Unmarshal(response.Body.Bytes(), &pulls); err != nil {
		t.Fatal(err, response.Body.String())
	}
	if response.Code != 200 || len(pulls) != 1 || pulls[0].Seconds != 150 || len(pulls[0].Players) != 1 || len(pulls[0].Targets) != 2 {
		t.Fatalf("unexpected encounters %d %#v", response.Code, pulls)
	}

	report := submit(t, handler, log, fixture(t, "rogue.json"), nil, "observed", "")
	if report.ActualDPS != 1240.0/150 || report.AllTargetDPS != 1440.0/150 || report.Target.Name != "Training Boss" {
		t.Fatalf("unexpected log metrics %#v", report)
	}
	if engine.input.Duration != 150 || len(engine.input.Actual["Death Mark"].Casts) != 1 {
		t.Fatalf("unexpected sim input %#v", engine.input)
	}
	if len(report.Findings) < 4 || report.Findings[0].Title != "Death Mark" || report.Findings[0].DPS != 160 {
		t.Fatalf("unexpected ranking %#v", report.Findings)
	}
	metrics := report.Findings[0].Metrics
	if len(metrics) != 2 || metrics[0].Label != "Casts" || metrics[0].Value != 1 ||
		metrics[0].Reference == nil || *metrics[0].Reference != 5 || metrics[1].Unit != "%" {
		t.Fatalf("unexpected Death Mark measurements %#v", metrics)
	}

	if engine.calls != 1 || len(report.Practice) != 4 || report.Practice[0].Profile.ID != tutor.DefaultProfile {
		t.Fatalf("expected all four profiles from one simulation, got %d profiles and %d simulations", len(report.Practice), engine.calls)
	}
	for _, view := range report.Practice {
		if view.Profile.ID == "execution" && (len(view.Findings) == 0 || view.Findings[0].Title != "Death") {
			t.Fatalf("execution profile missing death finding %#v", view)
		}
	}

	execution := submit(t, handler, log, fixture(t, "rogue.json"), nil, "observed", "execution")
	if execution.Profile.ID != "execution" || len(execution.Findings) < 2 || execution.Findings[0].Title != "Death" {
		t.Fatalf("unexpected execution review %#v", execution.Findings)
	}
	for _, finding := range execution.Findings {
		if finding.Category != tutor.Execution {
			t.Fatalf("unexpected execution category %q", finding.Category)
		}
	}

	for _, aura := range report.Auras {
		if aura.Name == "Battle Shout" && aura.Prepull == -8 && aura.Seconds == 130 {
			return
		}
	}
	t.Fatal("missing pre-pull buff", report.Auras)
}

func TestRealForeverWorkflow(t *testing.T) {
	catalog, err := forever.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := forever.NewEngine(catalog)
	if err != nil {
		t.Fatal(err)
	}
	reader := combatlog.NewReader(catalog)
	service, err := tutor.NewService(reader, engine, []tutor.Analyzer{coaches.DPS(), coaches.Rotation()})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(reader, service, catalog, wcl.NewClient(catalog))
	report := submit(t, handler, fixture(t, "sparse.txt"), fixture(t, "rogue.json"), nil, "observed", "")
	if report.Benchmark < 100 || report.Iterations != 100 {
		t.Fatalf("unexpected benchmark %.2f with %d iterations", report.Benchmark, report.Iterations)
	}
	timeline := report.Timeline
	if timeline.Replay == nil || len(timeline.Replay.Alternatives) == 0 {
		t.Fatalf("missing replay alternatives: %+v", timeline.Replay)
	}
	if len(timeline.Replay.Casts) != 3 || timeline.Replay.Alternatives[0].Gain <= 0 || len(timeline.Replay.Alternatives[0].Track.Casts) == 0 {
		t.Fatal("expected three manual replay casts and a higher-DPS alternative")
	}
	if timeline.Interval != 5 || len(timeline.Sim.Casts) < 20 || timeline.Sim.DPS <= 100 ||
		len(timeline.Sim.Damage) != 30 || len(timeline.Raid.Damage) != 30 ||
		timeline.Raid.DPS != report.ActualDPS || len(timeline.Raid.Casts) != 3 {
		t.Fatalf("unexpected timeline: sim %d casts %.1f DPS, raid %d casts %.1f DPS",
			len(timeline.Sim.Casts), timeline.Sim.DPS, len(timeline.Raid.Casts), timeline.Raid.DPS)
	}

	var deathMark bool
	for _, action := range report.Actions {
		if action.Name == "Death Mark" && action.SimCasts > 1 && action.Benchmark > 0 {
			deathMark = true
			break
		}
	}
	if !deathMark {
		t.Fatal("no Death Mark in real sim", report.Actions)
	}
	for _, finding := range report.Findings {
		if finding.Title == "Death Mark" && finding.DPS > 0 {
			return
		}
	}
	t.Fatal("no Death Mark estimate", report.Findings)
}

func TestFullSettingsAndTooltip(t *testing.T) {
	catalog, err := forever.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := forever.NewEngine(catalog)
	if err != nil {
		t.Fatal(err)
	}
	reader := combatlog.NewReader(catalog)
	service, err := tutor.NewService(reader, engine, []tutor.Analyzer{coaches.DPS()})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(reader, service, catalog, wcl.NewClient(catalog))
	settings := []byte(`{
		"player":{"class":"ClassRogue","race":"RaceOrc","talentsString":"005320012-320002-025210231321101151",
			"rotation":{"type":"TypeSimple","simple":{"specRotationJson":"{\"useSliceAndDice\":false}"}},
			"consumables":{"mhWeaponImbueId":8928,"ohWeaponImbueId":20844}},
		"raidBuffs":{"battleShout":2,"windfuryTotem":true},
		"debuffs":{"sunderArmor":true},
		"encounter":{"duration":60,"targets":[{"name":"Captured profile","level":63}]}
	}`)
	report := submit(t, handler, fixture(t, "sparse.txt"), fixture(t, "rogue.json"), settings, "export", "dps")
	if report.Benchmark < 100 || len(report.Equipment) != 17 {
		t.Fatalf("invalid full-settings report %.1f, equipment %d", report.Benchmark, len(report.Equipment))
	}

	sheet := report.TooltipPlayer
	if sheet == nil || sheet.Talents[14138] != 5 || sheet.Weapons[14].Speed <= 0 || len(sheet.Damage) != 7 || len(sheet.Stats) <= 14 || sheet.Stats[14] <= 0 {
		t.Fatalf("missing WoWSims tooltip inputs: %+v", sheet)
	}
	for _, item := range report.Equipment {
		if item.Quality == 0 {
			t.Errorf("missing gear quality for %s", item.Name)
		}
		if icon := catalog.Icon("item", item.ItemID); icon == "" || icon == "inv_misc_questionmark" {
			t.Errorf("sample gear has no item artwork for %s (%d)", item.Name, item.ItemID)
		}
	}

	for _, check := range []struct {
		path, text string
		code       int
	}{
		{"/api/profiles", "DPS impact", 200},
		{"/api/tooltip/spell/1325758", "Death Mark", 200},
		{"/api/tooltip/spell/1259812", "Energy cost reduced by 10%", 200},
		{"/api/tooltip/spell/20572", "Orc racial", 200},
		{"/api/tooltip/spell/17538", "Agility by 25", 200},
		{"/api/tooltip/spell/20007", "Strength Increased by 100", 200},
		{"/api/tooltip/item/278487", "+90 Attack Power (Beast)", 200},
		{"/api/tooltip/spell/13889", "movement speed by 4%", 200},
		{"/api/tooltip/item/250955", "180 against Beasts", 200},
		{"/api/tooltip/item/8928", "Instant Poison VI", 200},
		{"/api/tooltip/item/11815", "Hand of Justice", 200},
		{"/api/artwork/spell/1325758", "/icons/ability_creature_cursed_02.jpg", 307},
		{"/api/artwork/item/226829", "https://www.wowsims.com/forever/assets/icons/inv_helmet_41.jpg", 307},
		{"/api/artwork/item/226829?fallback", "/icons/slots/head.jpg", 307},
		{"/api/artwork/item/252483", "/icons/inv_chest_leather_08.jpg", 307},
		{"/api/artwork/item/252483?fallback", "/icons/slots/chest.jpg", 307},
		{"/api/artwork/item/277010", "/icons/fdid_7758822.jpg", 307},
		{"/api/artwork/item/278555", "/icons/fdid_8095489.jpg", 307},
		{"/api/artwork/item/281631", "/icons/fdid_8119728.jpg", 307},
		{"/api/artwork/item/276721", "/icons/slots/chest.jpg", 307},
		{"/api/artwork/spell/1309950", "/icons/fdid_252996.jpg", 307},
		{"/api/artwork/spell/433", "/icons/fdid_134062.jpg", 307},
		{"/api/artwork/spell/2147483647", "/icons/inv_misc_questionmark.jpg", 307},
	} {
		response := httptest.NewRecorder()
		handler.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765"+check.path, nil))
		if response.Code != check.code || !strings.Contains(response.Body.String()+response.Header().Get("Location"), check.text) {
			t.Errorf("%s: %d %s", check.path, response.Code, response.Body.String())
		}
	}
}

func submit(t *testing.T, handler *Handler, log, addon, settings []byte, mode, profile string) tutor.Report {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	options, _ := json.Marshal(tutor.Options{
		Profile: profile, Encounter: 1, Player: "Player-1-00000001", Iterations: 100, Slice: "auto", BuffMode: mode, MainPoison: 8928, OffPoison: 20844,
	})
	for _, field := range []struct {
		name string
		data []byte
	}{{"options", options}, {"export", addon}, {"settings", settings}} {
		if err := writer.WriteField(field.name, string(field.data)); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("log", "pull.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(log); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8765/api/analyze", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, req)
	if response.Code != 200 {
		t.Fatalf("analyze returned %d: %s", response.Code, response.Body.String())
	}
	var report tutor.Report
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestRejectForeignOrigin(t *testing.T) {
	handler := (&Handler{}).Routes()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8765/api/encounters", strings.NewReader("combat log"))
	req.Header.Set("Origin", "https://example.com")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusForbidden {
		t.Fatalf("got %d", response.Code)
	}
}

func TestImportedTea(t *testing.T) {
	sim := &fakeSimulator{}
	service, err := tutor.NewService(combatlog.NewReader(nil), sim, []tutor.Analyzer{coaches.DPS()})
	if err != nil {
		t.Fatal(err)
	}
	player := combatlog.Unit{GUID: "Player-WCL-10", Name: "Rogue"}
	boss := combatlog.Unit{GUID: "Creature-WCL-6-1", Name: "Boss"}
	data := &wcl.Import{
		Encounter: combatlog.Encounter{Index: 2, Seconds: 87, Players: []combatlog.Unit{player}, Targets: []combatlog.Unit{boss}},
		Events: []combatlog.Event{
			{Kind: "SPELL_CAST_SUCCESS", Source: player.GUID, Target: player.GUID, Name: "Restore Energy", ID: 9512},
			{Kind: "SWING_DAMAGE", Source: player.GUID, Target: boss.GUID, Name: "Melee", Amount: 8700},
		},
	}
	h := &Handler{tutor: service, imports: []cachedImport{{Key: "example", Import: data}}}
	for range 2 {
		r, err := h.analyzeImport(context.Background(), strings.NewReader("example"), tutor.Options{Player: player.GUID, Encounter: 2}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.ActualDPS != 100 || len(r.Timeline.Raid.Casts) != 1 || r.Timeline.Raid.Casts[0].Entity.ItemID != 7676 || r.Timeline.Raid.Casts[0].Name != "Thistle Tea" {
			t.Fatal(r.Timeline.Raid)
		}
		if len(sim.input.Actual["Thistle Tea"].Casts) != 1 {
			t.Fatal("missing tea use")
		}
	}
}
