package wcl

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/effects"
)

type report struct {
	StartTime float64
	Fights    []struct {
		ID                 int
		StartTime, EndTime float64
		Name               string
		Kill               bool
		FriendlyPlayers    []int
		EnemyNPCs          []struct{ ID int }
	}
	MasterData struct {
		Actors []struct {
			GameID              int32
			ID                  int
			Name, Type, SubType string
		}
		Abilities []struct {
			GameID int32
			Name   string
		}
	}
	Events, Deaths *eventPage
}
type eventPage struct {
	Data              []event
	NextPageTimestamp *float64
}
type event struct {
	AttackPower, ResourceActor, ResourceChange, ResourceChangeType, Waste int
	TalentTree                                                            []talent
	Expansion                                                             string
	Timestamp                                                             float64
	Type                                                                  string
	SourceID, TargetID, TargetInstance, HitType                           int
	AbilityGameID                                                         int32
	Ability                                                               struct {
		GUID int32
		Name string
	}
	Amount         float64
	Tick           bool
	Stack          int
	ClassResources []struct{ Type, Amount, Max int }
	Gear           []struct{ ID, PermanentEnchant, TemporaryEnchant int }
	Auras          []struct {
		Source  int
		Ability int32
		Name    string
	}
}
type Item struct {
	Temporary int `json:"temporaryEnchant,omitempty"`
	ID        int `json:"id"`
	Enchant   int `json:"enchant,omitempty"`
}
type Import struct {
	Prepull   map[string][]effects.Window `json:"-"`
	Races     map[string]string           `json:"races"`
	RaidHints []int32                     `json:"-"`
	Talents   map[string]string           `json:"talents"`
	Encounter combatlog.Encounter         `json:"encounter"`
	Player    string                      `json:"player"`
	Gear      map[string][]Item           `json:"gear"`
	Code      string                      `json:"code"`
	Events    []combatlog.Event           `json:"-"`
}

type builder struct {
	result  *Import
	start   float64
	rogues  map[int]bool
	enemies map[int]string
	npcIDs  map[int]int32
	targets map[string]bool
	spells  map[int32]string
}

func playerID(id int) string { return "Player-WCL-" + strconv.Itoa(id) }

func newBuilder(data *report, link selection) (*builder, error) {
	f := data.Fights[0]
	result := &Import{Races: map[string]string{}, Code: link.code, Talents: map[string]string{}, Gear: make(map[string][]Item)}
	result.Encounter = combatlog.Encounter{Index: f.ID, Name: f.Name, Seconds: (f.EndTime - f.StartTime) / 1000, Kill: f.Kill, Targets: []combatlog.Unit{}}
	// WCL gameVersion identifies the edition and logVersion the parser.
	// The fight offset can be several days into a multi-session report.
	if data.StartTime > 0 {
		result.Encounter.Log.Date = time.UnixMilli(int64(data.StartTime + f.StartTime)).UTC().Format(time.DateOnly)
		result.Encounter.Log.UTC = true
	}
	b := &builder{result: result, start: f.StartTime, rogues: map[int]bool{}, enemies: map[int]string{}, npcIDs: map[int]int32{}, targets: map[string]bool{}, spells: map[int32]string{}}
	friends := map[int]bool{}
	for _, id := range f.FriendlyPlayers {
		friends[id] = true
	}
	for _, a := range f.EnemyNPCs {
		b.enemies[a.ID] = fmt.Sprintf("NPC %d", a.ID)
	}
	classes := map[string]bool{}
	for _, a := range data.MasterData.Actors {
		if friends[a.ID] && a.Type == "Player" {
			classes[a.SubType] = true
		}
		if _, ok := b.enemies[a.ID]; ok {
			b.enemies[a.ID] = a.Name
			b.npcIDs[a.ID] = a.GameID
		}
		if !friends[a.ID] || !strings.EqualFold(a.Type, "Player") || !strings.EqualFold(a.SubType, "Rogue") {
			continue
		}
		b.rogues[a.ID] = true
		result.Encounter.Players = append(result.Encounter.Players, combatlog.Unit{GUID: playerID(a.ID), Name: a.Name})
		if a.ID == link.source {
			result.Player = playerID(a.ID)
		}
	}
	if len(b.rogues) == 0 {
		return nil, errors.New("no Rogue found in the selected fight")
	}
	for _, a := range data.MasterData.Abilities {
		b.spells[a.GameID] = a.Name
	}
	// Master data spans the report. These are candidates, never uptime evidence.
	for _, candidate := range []struct {
		class string
		id    int32
	}{
		{"Warrior", 11551}, {"Hunter", 20906}, {"Druid", 24932}, {"Druid", 21850},
		{"Paladin", 20217}, {"Paladin", 19838}, {"Shaman", 10442}, {"Shaman", 10627},
	} {
		if classes[candidate.class] && b.spells[candidate.id] != "" {
			result.RaidHints = append(result.RaidHints, candidate.id)
		}
	}
	return b, nil
}

var rankSuffix = regexp.MustCompile(` \(Rank [0-9]+\)$`)

func (b *builder) add(e event) {
	if e.Type == "combatantinfo" && b.rogues[e.SourceID] {
		player := playerID(e.SourceID)
		if e.Expansion == "forever" {
			b.result.Talents[player] = talentString(e.TalentTree)
		}
		// WCL equipment uses inventory order. WoWSims uses paper-doll order.
		if len(e.Gear) >= 16 {
			items := make([]Item, 17)
			for slot, index := range []int{0, 1, 2, 14, 4, 8, 9, 5, 6, 7, 10, 11, 12, 13, 15, 16, 17} {
				if index < len(e.Gear) {
					g := e.Gear[index]
					items[slot] = Item{ID: g.ID, Enchant: g.PermanentEnchant, Temporary: g.TemporaryEnchant}
				}
			}
			if items[14].ID > 0 {
				b.result.Gear[player] = items
			}
		}
		for _, a := range e.Auras {
			b.result.Events = append(b.result.Events, combatlog.Event{Kind: "SPELL_AURA_APPLIED", ID: a.Ability, Name: a.Name, Source: playerID(a.Source), Target: player, Aura: "BUFF"})
		}
		return
	}
	enemy := b.enemies[e.TargetID]
	own := b.rogues[e.SourceID]
	if !own && !b.rogues[e.TargetID] && enemy == "" {
		return
	}
	id := e.AbilityGameID
	if id == 0 {
		id = e.Ability.GUID
	}
	name := b.spells[id]
	if name == "" {
		name = e.Ability.Name
	}
	if name == "" {
		name = fmt.Sprintf("Spell %d", id)
	}
	event := combatlog.Event{At: time.Duration((e.Timestamp - b.start) * float64(time.Millisecond)), Source: playerID(e.SourceID), Target: playerID(e.TargetID), ID: id, Name: rankSuffix.ReplaceAllString(name, "")}
	if enemy != "" {
		event.Target = fmt.Sprintf("Creature-WCL-%d-%d", e.TargetID, max(1, e.TargetInstance))
	}
	// Cast resources describe the caster. Other snapshots can describe the victim.
	if own && (e.Type == "cast" && e.ResourceActor != 2 || (e.Type == "damage" || e.Type == "resourcechange") && e.ResourceActor == 1) {
		for _, r := range e.ClassResources {
			if r.Max <= 0 || r.Amount < 0 || r.Amount > r.Max {
				continue
			}
			event.InfoGUID = event.Source
			switch r.Type {
			case 0:
				event.PowerName, event.Power, event.MaxPower = "Mana", r.Amount, r.Max
			case 1, 3:
				if r.Max > 200 && r.Max%10 == 0 {
					r.Amount /= 10
					r.Max /= 10
				}
				event.PowerName, event.Power, event.MaxPower = "Energy", r.Amount, r.Max
				if r.Type == 1 {
					event.PowerName = "Rage"
				} else {
					event.Energy, event.MaxEnergy = r.Amount, r.Max
				}
			case 4:
				event.Points, event.MaxPoints = r.Amount, r.Max
			}
		}
	}
	switch e.Type {
	case "resourcechange":
		if !b.rogues[e.TargetID] || e.ResourceChange <= 0 {
			return
		}
		event.GainResource = combatlog.ResourceName(e.ResourceChangeType)
		if event.GainResource == "" {
			return
		}
		event.Kind = "RESOURCE_GAIN"
		event.Gain = max(0, e.ResourceChange-e.Waste)
	case "cast":
		if own && e.ResourceActor == 1 {
			event.AttackPower = e.AttackPower
		}
		if own && id == 1 {
			event.Kind = "SWING_CAST"
			break
		}
		if !own || id <= 1 {
			return
		}
		event.Kind = "SPELL_CAST_SUCCESS"
		// Class-specific active racials in Forever sim/core/racials.go.
		switch id {
		case 1259812:
			b.result.Races[event.Source] = "Gnome"
		case 20572:
			b.result.Races[event.Source] = "Orc"
		case 20554:
			b.result.Races[event.Source] = "Troll"
		case 20594:
			b.result.Races[event.Source] = "Dwarf"
		}

	case "damage":
		if !own || enemy == "" {
			return
		}
		if !b.targets[event.Target] {
			b.targets[event.Target] = true
			if e.TargetInstance > 1 {
				enemy += fmt.Sprintf(" #%d", e.TargetInstance)
			}
			b.result.Encounter.Targets = append(b.result.Encounter.Targets, combatlog.Unit{GUID: event.Target, Name: enemy, NPCID: b.npcIDs[e.TargetID]})
		}
		event.Amount = max(0, e.Amount)
		switch e.HitType {
		case 0:
			event.Outcome = "Miss"
		case 1:
			event.Outcome = "Hit"
		case 2:
			event.Outcome = "Crit"
		case 6:
			event.Outcome = "Glance"
		case 7:
			event.Outcome = "Dodge"
		case 8:
			event.Outcome = "Parry"
		default:
			event.Outcome = "Other"
		}
		if e.ResourceActor == 1 {
			event.AttackPower = e.AttackPower
		}
		event.Kind = "SPELL_DAMAGE"
		if e.Tick {
			event.Kind = "SPELL_PERIODIC_DAMAGE"
		}
		if id == 1 || name == "Melee" {
			event.Kind, event.Name, event.ID = "SWING_DAMAGE", "Melee", 0
			if e.Amount == 0 {
				event.Kind = "SWING_MISSED"
				if e.HitType == 8 {
					event.Miss = "PARRY"
				}
			}
		}
	case "death":
		event.Kind = "UNIT_DIED"
	case "applybuff", "refreshbuff", "removebuff", "applybuffstack", "removebuffstack",
		"applydebuff", "refreshdebuff", "removedebuff", "applydebuffstack", "removedebuffstack":
		event.Aura = "BUFF"
		if strings.Contains(e.Type, "debuff") {
			event.Aura = "DEBUFF"
		}
		switch {
		case strings.HasSuffix(e.Type, "stack"):
			event.Stacks = e.Stack
			event.Kind = "SPELL_AURA_APPLIED_DOSE"
			if strings.HasPrefix(e.Type, "remove") {
				event.Kind = "SPELL_AURA_REMOVED_DOSE"
			}
		case strings.HasPrefix(e.Type, "refresh"):
			event.Kind = "SPELL_AURA_REFRESH"
		case strings.HasPrefix(e.Type, "remove"):
			event.Kind = "SPELL_AURA_REMOVED"
		default:
			event.Kind = "SPELL_AURA_APPLIED"
		}
	default:
		return
	}
	b.result.Events = append(b.result.Events, event)
}

func (b *builder) finish() (*Import, error) {
	if len(b.result.Encounter.Targets) == 0 {
		return nil, errors.New("no Rogue damage to enemy NPCs in this fight")
	}
	return b.result, nil
}
