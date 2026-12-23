// Package tutor compares a recorded pull with a simulated benchmark.
package tutor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"rotationtutor/internal/combatlog"
)

type Options struct {
	Profile    string `json:"profile"`
	Encounter  int    `json:"encounter"`
	Player     string `json:"player"`
	Target     string `json:"target"`
	BuffMode   string `json:"buffMode"`
	Iterations int    `json:"iterations"`
	Slice      string `json:"slice"`
	MainPoison int32  `json:"mainPoison"`
	OffPoison  int32  `json:"offPoison"`
}

type Spell struct {
	Name string
	IDs  []int32
}

var (
	DeathMark = Spell{"Death Mark", []int32{1316709, 1325756, 1325757, 1325758}}
	Slice     = Spell{"Slice and Dice", []int32{5171, 6774}}
	Rupture   = Spell{"Rupture", []int32{1943, 8639, 8640, 11273, 11274, 11275}}
	Garrote   = Spell{"Garrote", []int32{703, 8631, 8632, 8633, 11289, 11290}}
	BloodFury = Spell{"Blood Fury", []int32{20572}}
	Vanish    = Spell{"Vanish", []int32{1856, 1857}}
	Prep      = Spell{"Preparation", []int32{14185}}
)

func (s Spell) Matches(id int32, name string) bool {
	return slices.Contains(s.IDs, id) || strings.EqualFold(s.Name, name)
}

type Aura struct {
	Personal  bool    `json:"personal,omitempty"`
	Prepull   float64 `json:"prepull,omitempty"`
	Estimated bool    `json:"estimated,omitempty"`

	ID       int32    `json:"id"`
	Name     string   `json:"name"`
	Side     string   `json:"side"`
	Seconds  float64  `json:"seconds"`
	Coverage float64  `json:"coverage"`
	Applied  bool     `json:"applied"`
	Windows  []Window `json:"-"`
	Modeled  string   `json:"modeled,omitempty"`
}

type Sample struct {
	SpellID int32
	ItemID  int32
	LogIDs  []int32
	Name    string
	Casts   float64
	DPS     float64
	Uptime  float64
}

type Comparison struct {
	Values         []float64
	Procs          map[int32]bool
	FirstIteration TimelineTrack
	DPS            float64
	Spread         float64
	Iterations     int
	Actions        []Sample
}

type SimInput struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Entity Entity `json:"entity"`
}
type TooltipPlayer struct {
	ProcParents map[int32]int32 `json:"procParents,omitempty"`
	Stats       []float64       `json:"stats"`
	Damage      []float64       `json:"damage"`
	Healing     float64         `json:"healing"`
	Class       int32           `json:"playerClass"`
	Form        int32           `json:"form"`
	Talents     map[int32]int   `json:"talents"`
	Weapons     map[int]Weapon  `json:"weapons"`
}
type Weapon struct {
	Min   float64 `json:"weaponDamageMin"`
	Max   float64 `json:"weaponDamageMax"`
	Speed float64 `json:"weaponSpeed"`
}
type Model struct {
	ComboSources  map[int32]ComboSource
	TooltipPlayer *TooltipPlayer
	Inputs        []SimInput
	Replay        *Replay
	Equipment     []Equipment
	Baseline      Comparison
	Without       map[string]float64
	Buffs         map[string]string
}

type Input struct {
	FromReport   bool
	RaidHints    []int32
	DamageSpells map[int32]bool
	PoisonHands  map[int32]int
	Raid         TimelineTrack
	ActiveUntil  float64
	Export       []byte
	Settings     []byte
	Options      Options
	Duration     float64
	Target       combatlog.Unit
	Auras        []Aura
	Actual       map[string]Observed
	Casts        map[int32][]float64
}

type Simulator interface {
	Compare(context.Context, Input) (Model, error)
}

type Service struct {
	log       *combatlog.Reader
	sim       Simulator
	analyzers map[string]Analyzer
	profiles  []Profile
}

func NewService(log *combatlog.Reader, sim Simulator, analyzers []Analyzer) (*Service, error) {
	service := &Service{log: log, sim: sim, analyzers: make(map[string]Analyzer)}
	for _, analyzer := range analyzers {
		profile := analyzer.Profile()
		if profile.ID == "" || profile.Label == "" || service.analyzers[profile.ID] != nil {
			return nil, fmt.Errorf("invalid or duplicate tutor profile %q", profile.ID)
		}
		service.analyzers[profile.ID] = analyzer
		service.profiles = append(service.profiles, profile)
	}
	if service.analyzers[DefaultProfile] == nil {
		return nil, fmt.Errorf("missing default tutor profile %q", DefaultProfile)
	}
	slices.SortFunc(service.profiles, func(a, b Profile) int {
		if a.ID == DefaultProfile {
			return -1
		}
		if b.ID == DefaultProfile {
			return 1
		}
		return cmp.Compare(a.Label, b.Label)
	})
	return service, nil
}

func (s *Service) Profiles() []Profile { return slices.Clone(s.profiles) }

type Observed struct {
	Casts  []float64
	Damage float64
}

const DefaultProfile = "dps"

type Profile struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Review struct {
	Pull     combatlog.Pull
	Target   combatlog.Unit
	Auras    []Aura
	Actions  []Action
	Baseline Comparison
	Without  map[string]float64
}

type Analyzer interface {
	Profile() Profile
	Analyze(Review) []Finding
}

type Finding struct {
	Focus    string          `json:"focus,omitempty"`
	IssueAt  []float64       `json:"issueAt,omitempty"`
	Category Category        `json:"category"`
	Entity   Entity          `json:"entity,omitempty"`
	Title    string          `json:"title"`
	Metrics  []FindingMetric `json:"metrics"`
	DPS      float64         `json:"dps,omitempty"`
	Times    []float64       `json:"times,omitempty"`
}

type FindingMetric struct {
	Label          string   `json:"label"`
	Value          float64  `json:"value"`
	Reference      *float64 `json:"reference,omitempty"`
	ReferenceLabel string   `json:"referenceLabel,omitempty"`
	Unit           string   `json:"unit,omitempty"`
}

type Category string

const (
	Rotation  Category = "rotation"
	Cooldown  Category = "cooldown"
	Execution Category = "execution"
)

type Entity struct {
	SpellID int32 `json:"spellId,omitempty"`
	ItemID  int32 `json:"itemId,omitempty"`
}

type Action struct {
	Entity    Entity    `json:"entity,omitempty"`
	Uptime    float64   `json:"-"`
	Name      string    `json:"name"`
	DPS       float64   `json:"dps"`
	Benchmark float64   `json:"benchmark"`
	Casts     []float64 `json:"casts"`
	SimCasts  float64   `json:"simCasts"`
	Tracked   bool      `json:"tracked"`
}

type Equipment struct {
	EnchantSpell int32  `json:"enchantSpell,omitempty"`
	Enchant      string `json:"enchant,omitempty"`
	ItemID       int32  `json:"itemId"`
	Quality      int32  `json:"quality,omitempty"`
	Name         string `json:"name"`
}

type PracticeView struct {
	Profile  Profile   `json:"profile"`
	Findings []Finding `json:"findings"`
}

type Report struct {
	TooltipPlayer *TooltipPlayer      `json:"tooltipPlayer,omitempty"`
	AtOrAbove     int                 `json:"atOrAbove"`
	Inputs        []SimInput          `json:"inputs,omitempty"`
	Timeline      RotationTimeline    `json:"timeline"`
	Practice      []PracticeView      `json:"practice"`
	Equipment     []Equipment         `json:"equipment"`
	Profile       Profile             `json:"profile"`
	Encounter     combatlog.Encounter `json:"encounter"`
	Player        combatlog.Unit      `json:"player"`
	Target        combatlog.Unit      `json:"target"`
	ActualDPS     float64             `json:"actualDps"`
	AllTargetDPS  float64             `json:"allTargetDps"`
	Benchmark     float64             `json:"benchmark"`
	Spread        float64             `json:"spread"`
	Iterations    int                 `json:"iterations"`
	Findings      []Finding           `json:"findings"`
	Actions       []Action            `json:"actions"`
	Auras         []Aura              `json:"auras"`
}

func (s *Service) Analyze(ctx context.Context, log io.Reader, export, settings []byte, options Options) (Report, error) {
	pull, err := s.log.Read(ctx, log, options.Encounter, options.Player)
	if err != nil {
		return Report{}, err
	}
	return s.AnalyzePull(ctx, pull, export, settings, options)
}

func (s *Service) AnalyzePull(ctx context.Context, pull combatlog.Pull, export, settings []byte, options Options) (Report, error) {
	profile := options.Profile
	if profile == "" {
		profile = DefaultProfile
	}
	analyzer := s.analyzers[profile]
	if analyzer == nil {
		return Report{}, fmt.Errorf("unknown tutor profile %q", profile)
	}
	target, bossDamage, allDamage, err := selectTarget(pull, options.Target)
	if err != nil {
		return Report{}, err
	}
	input := Input{
		FromReport: pull.FromReport, RaidHints: pull.RaidHints, DamageSpells: map[int32]bool{}, PoisonHands: poisonHands(pull, target.GUID),
		Export: export, Settings: settings, Options: options,
		Duration: pull.Seconds, Target: target, Auras: collectAuras(pull, target.GUID, options.BuffMode == "raid"),
		Actual: map[string]Observed{}, Casts: map[int32][]float64{},
	}
	actualNames := map[int32]string{0: "Melee"}
	for _, event := range pull.Events {
		if event.At < 0 || event.At.Seconds() > pull.Seconds || event.Source != pull.Player.GUID {
			continue
		}
		if event.Kind == "RESOURCE_GAIN" || event.Kind == "SWING_CAST" {
			continue
		}
		name, _ := castIdentity(event.ID, event.Name)
		if name == "" {
			continue
		}
		for _, spell := range []Spell{DeathMark, Slice, Rupture, Garrote, BloodFury, Vanish, Prep} {
			if spell.Matches(event.ID, name) {
				name = spell.Name
				break
			}
		}
		actualNames[event.ID] = name
		observed := input.Actual[name]
		if event.Kind == "SPELL_CAST_SUCCESS" {
			at := event.At.Seconds()
			input.Casts[event.ID] = append(input.Casts[event.ID], at)
			if event.Target == target.GUID || !combatlog.IsEnemy(event.Target) {
				observed.Casts = append(observed.Casts, at)
			}
		}
		if event.Target == target.GUID {
			if event.Amount > 0 {
				input.DamageSpells[event.ID] = true
			}
			observed.Damage += event.Amount
		}
		input.Actual[name] = observed
	}
	input.Raid = raidTimeline(pull, target.GUID, bossDamage/pull.Seconds)
	input.ActiveUntil = pull.Seconds
	for _, event := range pull.Events {
		if event.Kind == "UNIT_DIED" && event.Target == pull.Player.GUID {
			input.ActiveUntil = event.At.Seconds()
			break
		}
	}
	model, err := s.sim.Compare(ctx, input)
	if err != nil {
		return Report{}, err
	}
	report := Report{
		TooltipPlayer: model.TooltipPlayer,
		Encounter:     pull.Encounter, Player: pull.Player, Target: target, Profile: analyzer.Profile(),
		ActualDPS: bossDamage / pull.Seconds, AllTargetDPS: allDamage / pull.Seconds,
		Benchmark: model.Baseline.DPS, Spread: model.Baseline.Spread, Iterations: model.Baseline.Iterations,
		Auras: input.Auras, Equipment: model.Equipment, Inputs: model.Inputs,
	}
	for _, value := range model.Baseline.Values {
		if value >= report.ActualDPS {
			report.AtOrAbove++
		}
	}
	report.Timeline = RotationTimeline{Values: model.Baseline.Values, Interval: TimelineInterval, Sim: model.Baseline.FirstIteration,
		Raid: input.Raid, Replay: model.Replay}
	report.Timeline.annotateResources(model.ComboSources)
	for i := range report.Auras {
		aura := &report.Auras[i]
		aura.Modeled = model.Buffs[AuraKey(*aura)]
		if aura.Side == "Player buff" && aura.Modeled == "" && model.Baseline.Procs[aura.ID] {
			aura.Modeled = "Simulated"
		}
	}
	report.Actions = buildActions(input, model.Baseline, actualNames)
	review := Review{Pull: pull, Target: target, Actions: report.Actions, Auras: report.Auras, Baseline: model.Baseline, Without: model.Without}
	for _, option := range s.profiles {
		findings := s.analyzers[option.ID].Analyze(review)
		report.Practice = append(report.Practice, PracticeView{Profile: option, Findings: findings})
		if option.ID == profile {
			report.Findings = findings
		}
	}
	return report, nil
}

func selectTarget(pull combatlog.Pull, requested string) (combatlog.Unit, float64, float64, error) {
	damage := map[string]float64{}
	all := 0.0
	for _, e := range pull.Events {
		if e.Source == pull.Player.GUID && combatlog.IsEnemy(e.Target) && e.At >= 0 && e.At.Seconds() <= pull.Seconds {
			damage[e.Target] += e.Amount
			all += e.Amount
		}
	}
	var chosen combatlog.Unit
	for _, target := range pull.Targets {
		if target.GUID == requested || (requested == "" && (chosen.GUID == "" || damage[target.GUID] > damage[chosen.GUID])) {
			chosen = target
		}
	}
	if chosen.GUID == "" || all <= 0 {
		return chosen, 0, all, errors.New("no supported damage records found for this player or target")
	}
	return chosen, damage[chosen.GUID], all, nil
}
