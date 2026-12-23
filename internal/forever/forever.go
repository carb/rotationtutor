// Package forever adapts the public WoWSims engine to the tutor.
package forever

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"rotationtutor/internal/tutor"

	"github.com/wowsims/forever/sim"
	"github.com/wowsims/forever/sim/core"
	pb "github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/simsignals"
	"github.com/wowsims/forever/sim/core/spelldata"
	"github.com/wowsims/forever/sim/rogue"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

//go:embed rogue.apl.json
var presetAPL []byte

var register sync.Once

type Engine struct {
	catalog *Catalog
	slot    chan struct{}
}

func NewEngine(catalog *Catalog) (*Engine, error) {
	if !core.WITH_DB {
		return nil, errors.New("the WoWSims item database is missing. Build with make build or -tags=with_db")
	}
	register.Do(sim.RegisterAll)
	return &Engine{catalog: catalog, slot: make(chan struct{}, 1)}, nil
}

func (e *Engine) Compare(ctx context.Context, input tutor.Input) (model tutor.Model, err error) {
	select {
	case e.slot <- struct{}{}:
		defer func() { <-e.slot }()
	case <-ctx.Done():
		return model, ctx.Err()
	}
	// Upstream treats invalid gear and some APL setup failures as panics.
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("WoWSims rejected the setup: %v", failure)
		}
	}()

	request, err := makeRequest(input)
	if err != nil {
		return model, err
	}
	if input.Options.BuffMode == "export" {
		if len(bytes.TrimSpace(input.Settings)) == 0 && !isFull(input.Export) {
			return model, errors.New("the WoWSims buffs option needs a full WoWSims JSON export")
		}
	} else {
		e.catalog.configureObserved(request, input, &model)
	}
	request.SimOptions.SaveAllValues = true
	model.Baseline, err = run(ctx, request, false)
	request.SimOptions.SaveAllValues = false
	if err != nil {
		return model, err
	}
	// Keep the optimizer's reference independent of the displayed seed.
	values := model.Baseline.Values
	if len(values) > 0 {
		representative, display := referenceSeeds(values, input.Raid.DPS)
		trace := func(index int) (tutor.TimelineTrack, error) {
			one := proto.CloneOf(request)
			one.SimOptions.Iterations = 1
			one.SimOptions.RandomSeed += int64(index)
			example, err := run(ctx, one, true)
			if err != nil {
				return tutor.TimelineTrack{}, err
			}
			if math.Abs(example.DPS-values[index]) > 0.001 {
				return tutor.TimelineTrack{}, errors.New("WoWSims seed did not reproduce its sampled DPS")
			}
			track := example.FirstIteration
			track.DPS = example.DPS
			return track, nil
		}
		model.Baseline.FirstIteration, err = trace(representative)
		if err != nil {
			return model, err
		}
		model.Replay = replay(ctx, request, input, model.Baseline)
		if display != representative {
			model.Baseline.FirstIteration, err = trace(display)
			if err != nil {
				return model, err
			}
		}
	}
	if mob := request.Encounter.Targets[0].MobType; mob != pb.MobType_MobTypeUnknown {
		model.Inputs = append(model.Inputs, tutor.SimInput{Name: input.Target.Name, Source: strings.TrimPrefix(mob.String(), "MobType")})
	}
	model.Without = map[string]float64{}
	player := request.Raid.Parties[0].Players[0]
	gear := core.ProtoToEquipment(player.Equipment)
	model.TooltipPlayer = e.catalog.tooltipPlayer(request, gear)
	model.ComboSources = comboSources(model.TooltipPlayer.Talents)
	for _, item := range gear {
		if item.ID > 0 {
			enchant, spell := e.catalog.Enchant(item.Enchant.EffectID)
			model.Equipment = append(model.Equipment, tutor.Equipment{ItemID: item.ID, Name: item.Name, Quality: int32(e.catalog.items[item.ID].GetQuality()),
				EnchantSpell: spell, Enchant: enchant})
		}
	}
	if input.FromReport && (model.Replay == nil || model.Replay.Mismatch) {
		return model, ctx.Err()
	}
	for _, spell := range []tutor.Spell{tutor.DeathMark, tutor.Slice, tutor.Rupture, tutor.Garrote, tutor.BloodFury, tutor.Vanish, tutor.Prep} {
		casts, uptime := uses(model.Baseline, spell.Name)
		actual := input.Actual[spell.Name]
		shortfall := casts >= 0.6 && float64(len(actual.Casts)) < casts*0.82
		for _, aura := range input.Auras {
			if (aura.Side == "Your target debuff" || aura.Side == "Player buff") && spell.Matches(aura.ID, aura.Name) && uptime > 0 && aura.Seconds < uptime*0.82 {
				shortfall = shortfall || casts >= 0.6
			}
		}
		if !shortfall || ctx.Err() != nil {
			continue
		}
		variant := proto.CloneOf(request)
		rotation := variant.Raid.Parties[0].Players[0].Rotation
		if !disable(rotation, spell) {
			continue
		}
		result, variantErr := run(ctx, variant, false)
		if variantErr != nil {
			continue
		}
		remaining, _ := uses(result, spell.Name)
		// An imported APL can also call an action through autocast. Require the
		// resulting metrics to confirm that the intended presses disappeared.
		if remaining <= 0.01 {
			model.Without[spell.Name] = result.DPS
		}
	}
	if ctx.Err() != nil {
		return model, ctx.Err()
	}
	return model, nil
}

type addonExport struct {
	Name    string `json:"name"`
	Class   string `json:"class"`
	Race    string `json:"race"`
	Talents string `json:"talents"`
	Flavor  string `json:"flavor"`
	Level   int    `json:"level"`
	Gear    struct {
		Items []json.RawMessage `json:"items"`
	} `json:"gear"`
	Professions []struct {
		Name  string `json:"name"`
		Level int32  `json:"level"`
	} `json:"professions"`
	Rotation json.RawMessage `json:"rotation"`
}

func isFull(data []byte) bool {
	var envelope struct {
		Player json.RawMessage `json:"player"`
	}
	return json.Unmarshal(data, &envelope) == nil && len(envelope.Player) > 0 && string(envelope.Player) != "null"
}

func makeRequest(input tutor.Input) (*pb.RaidSimRequest, error) {
	unmarshal := protojson.UnmarshalOptions{DiscardUnknown: true}
	settings := &pb.IndividualSimSettings{}
	full := input.Settings
	if isFull(input.Export) && len(bytes.TrimSpace(full)) == 0 {
		full = input.Export
	}
	if len(bytes.TrimSpace(full)) > 0 {
		if err := unmarshal.Unmarshal(full, settings); err != nil || settings.Player == nil {
			return nil, errors.New("WoWSims settings must be a full individual-sim JSON export with a player")
		}
		if settings.GetPlayer().GetClass() != pb.Class_ClassRogue {
			return nil, errors.New("the WoWSims settings need to be from the Forever Rogue simulator")
		}
		if max(settings.ApiVersion, settings.Player.ApiVersion) > core.GetCurrentProtoVersion() {
			return nil, errors.New("this WoWSims export uses a newer format than the pinned simulator")
		}
	}
	player := settings.Player
	if player == nil {
		player = &pb.Player{Class: pb.Class_ClassRogue, ReactionTimeMs: 100}
	}
	if len(bytes.TrimSpace(input.Export)) > 0 && !isFull(input.Export) {
		if err := applyAddon(unmarshal, player, input.Export); err != nil {
			return nil, err
		}
	}
	if player.GetEquipment() == nil || len(player.GetEquipment().GetItems()) == 0 {
		return nil, errors.New("export the rogue with gear included")
	}
	if player.Race == pb.Race_RaceUnknown {
		return nil, errors.New("export the rogue with race included")
	}
	if err := validateGear(player.Equipment); err != nil {
		return nil, err
	}
	if player.EnableItemSwap {
		if err := validateGear(&pb.EquipmentSpec{Items: player.GetItemSwap().GetItems()}); err != nil {
			return nil, fmt.Errorf("item swap: %w", err)
		}
	}
	if err := validateTalents(player.TalentsString); err != nil {
		return nil, err
	}
	player.Database = nil // The pinned item database is authoritative for both sides.
	rogueSpec := player.GetRogue()
	if rogueSpec == nil {
		rogueSpec = &pb.Rogue{}
	}
	if rogueSpec.Options == nil {
		rogueSpec.Options = &pb.Rogue_Options{}
	}
	player.Spec = &pb.Player_Rogue{Rogue: rogueSpec}
	if player.Consumables == nil {
		player.Consumables = &pb.ConsumesSpec{}
	}
	if input.Options.BuffMode != "export" {
		if len(input.Casts[tutor.RestoreEnergyID]) > 0 && player.Consumables.ConjuredId == 0 {
			player.Consumables.ConjuredId = tutor.ThistleTeaID
		}
		if len(input.Casts[tutor.FrenzySpellID]) > 0 && player.Consumables.OffensivePotId == 0 {
			player.Consumables.OffensivePotId = tutor.FrenzyPotionID
		}
	}
	if input.Options.MainPoison != 0 {
		player.Consumables.MhWeaponImbueId = input.Options.MainPoison
	}
	if input.Options.OffPoison != 0 {
		player.Consumables.OhWeaponImbueId = input.Options.OffPoison
	}
	if err := configureRotation(player, input.Options.Slice); err != nil {
		return nil, err
	}

	encounter := settings.Encounter
	if encounter == nil {
		target := core.FreshDefaultTargetConfig()
		target.Name = input.Target.Name
		// https://www.wowhead.com/forever/npc=259867/chillhowl
		// Khalith the Dreadspinner and Broodweaver Arrax share the Beast bonuses.
		switch input.Target.NPCID {
		case 259867, 259902, 271308:
			target.MobType = pb.MobType_MobTypeBeast
		case 259913: // Umbrinoth
			target.MobType = pb.MobType_MobTypeDemon
		}
		target.TankIndex = -1
		target.MinBaseDamage = 0
		target.SwingSpeed = 0
		encounter = &pb.Encounter{Targets: []*pb.Target{target}, ExecuteProportion_20: 0.2, ExecuteProportion_35: 0.35}
	} else {
		if len(encounter.Targets) != 1 || encounter.Targets[0].GetDisabledAtStart() {
			return nil, errors.New("set the WoWSims encounter to one enabled target before exporting")
		}
		encounter.Targets[0].TankIndex = -1
	}
	encounter.Duration = input.Duration
	encounter.DurationVariation = 0
	return &pb.RaidSimRequest{
		Type:       pb.SimType_SimTypeIndividual,
		Encounter:  encounter,
		Raid:       &pb.Raid{Buffs: settings.RaidBuffs, Debuffs: settings.Debuffs, Parties: []*pb.Party{{Players: []*pb.Player{player}, Buffs: settings.PartyBuffs}}},
		SimOptions: &pb.SimOptions{Iterations: int32(input.Options.Iterations), RandomSeed: 12407},
	}, nil
}

func validateGear(gear *pb.EquipmentSpec) error {
	if len(gear.GetItems()) > int(pb.ItemSlot_ItemSlotRanged)+1 {
		return errors.New("the gear export has too many slots")
	}
	for _, equipped := range gear.GetItems() {
		itemID := equipped.GetId()
		if itemID == 0 {
			continue
		}
		item := core.GetItemByID(itemID)
		if item == nil {
			return fmt.Errorf("item %d is missing from the pinned WoWSims database", itemID)
		}
		if enchant := equipped.GetEnchant(); enchant != 0 && core.GetEnchantByEffectID(enchant) == nil {
			return fmt.Errorf("%s uses enchant %d, which is missing from the pinned WoWSims database", item.Name, enchant)
		}
	}
	return nil
}

func validateTalents(raw string) error {
	trees := strings.Split(raw, "-")
	if len(trees) > len(rogue.TalentTreeSizes) || raw == "" || raw == "--" {
		return errors.New("export the rogue with Forever talents included")
	}
	for i, tree := range trees {
		if len(tree) > rogue.TalentTreeSizes[i] {
			return errors.New("talent string does not fit the Forever Rogue talent trees")
		}
		for _, rank := range tree {
			if rank < '0' || rank > '5' {
				return errors.New("invalid rank in the rogue talent string")
			}
		}
	}
	return nil
}

func applyAddon(unmarshal protojson.UnmarshalOptions, player *pb.Player, data []byte) error {
	var addon addonExport
	if err := json.Unmarshal(data, &addon); err != nil || !strings.EqualFold(addon.Class, "rogue") {
		return errors.New("paste the WoWSims Exporter JSON for a Forever Rogue")
	}
	if addon.Flavor != "" && addon.Flavor != "forever" {
		return errors.New("the addon export is from a different WoW game version")
	}
	if addon.Level != 0 && addon.Level != core.CharacterLevel {
		return fmt.Errorf("the pinned sim expects a level %d rogue", core.CharacterLevel)
	}
	if addon.Talents != "" && addon.Talents != "--" {
		player.TalentsString = addon.Talents
	}
	if addon.Name != "" {
		player.Name = addon.Name
	}
	normalize := func(s string) string {
		return strings.ToLower(strings.NewReplacer(" ", "", "-", "", "'", "").Replace(s))
	}
	if addon.Race != "" {
		player.Race = pb.Race_RaceUnknown
		for name, number := range pb.Race_value {
			if normalize(strings.TrimPrefix(name, "Race")) == normalize(addon.Race) {
				player.Race = pb.Race(number)
				break
			}
		}
	}
	if addon.Gear.Items != nil {
		gear := &pb.EquipmentSpec{}
		for slot, row := range addon.Gear.Items {
			item := &pb.ItemSpec{}
			if string(row) != "null" {
				if err := unmarshal.Unmarshal(row, item); err != nil {
					return fmt.Errorf("invalid addon gear entry: %w", err)
				}
			}
			// WCL supplies enchant effect IDs separately from the permanent enchant.
			if slot == int(pb.ItemSlot_ItemSlotMainHand) || slot == int(pb.ItemSlot_ItemSlotOffHand) {
				var weapon struct{ TemporaryEnchant int32 }
				if json.Unmarshal(row, &weapon) == nil && weapon.TemporaryEnchant == 1643 {
					if player.Consumables == nil {
						player.Consumables = &pb.ConsumesSpec{}
					}
					if slot == int(pb.ItemSlot_ItemSlotMainHand) {
						player.Consumables.MhImbueId = 12404
					} else {
						player.Consumables.OhImbueId = 12404
					}
				}
			}
			gear.Items = append(gear.Items, item)
		}
		player.Equipment = gear
	}
	if addon.Professions != nil {
		if len(addon.Professions) > 2 {
			return errors.New("the addon export has more than two professions")
		}
		player.Profession1, player.Profession2, player.Prof1Rank, player.Prof2Rank = 0, 0, 0, 0
		for i, entry := range addon.Professions {
			var profession pb.Profession
			for name, number := range pb.Profession_value {
				if normalize(name) == normalize(entry.Name) {
					profession = pb.Profession(number)
					break
				}
			}
			if profession == pb.Profession_ProfessionUnknown {
				return fmt.Errorf("unsupported profession %q", entry.Name)
			}
			if i == 0 {
				player.Profession1, player.Prof1Rank = profession, entry.Level
			} else {
				player.Profession2, player.Prof2Rank = profession, entry.Level
			}
		}
	}
	if len(addon.Rotation) > 0 && string(addon.Rotation) != "null" {
		rotation := &pb.APLRotation{}
		if err := unmarshal.Unmarshal(addon.Rotation, rotation); err != nil {
			return fmt.Errorf("invalid addon rotation: %w", err)
		}
		player.Rotation = rotation
	}
	return nil
}

func configureRotation(player *pb.Player, slice string) error {
	existing := player.GetRotation()
	if len(existing.GetPriorityList()) > 0 && existing.GetType() != pb.APLRotation_TypeSimple {
		if slice != "auto" && slice != "" {
			return errors.New("edit Slice and Dice in the imported custom APL or select From build")
		}
		return nil
	}
	rotation := &pb.APLRotation{}
	if err := protojson.Unmarshal(presetAPL, rotation); err != nil {
		return err
	}
	talents := strings.Split(player.TalentsString, "-")[0]
	simple := &pb.Rogue_Rotation{UseSliceAndDice: len(talents) > 5 && talents[5] == '3'}
	if value := existing.GetSimple().GetSpecRotationJson(); value != "" {
		if err := protojson.Unmarshal([]byte(value), simple); err != nil {
			return fmt.Errorf("invalid configurable Rogue rotation: %w", err)
		}
	}
	if slice != "" && slice != "auto" {
		simple.UseSliceAndDice = slice == "on"
	}
	values := map[string]bool{"Use Slice and Dice": simple.UseSliceAndDice, "Use Backstab": simple.UseBackstab, "Use Expose Armor": simple.UseExposeArmor, "Start In Stealth": simple.StartInStealth}
	// JSON-merging through the preset keeps the APL's spell IDs and conditions intact.
	for _, variable := range rotation.ValueVariables {
		if value, ok := values[variable.Name]; ok {
			variable.Value.GetConst().Val = strconv.FormatBool(value)
		}
	}
	ranks := map[int32][2]int32{}
	if simple.UseBackstabRank_9 {
		ranks[11281] = [2]int32{25300, 9}
	}
	if simple.UseEviscerateRank_9 {
		ranks[11300] = [2]int32{31016, 9}
	}
	if len(ranks) > 0 {
		replaceSpellIDs(rotation.ProtoReflect(), ranks)
	}

	var scheduled []*pb.APLListItem
	cooldowns := existing.GetSimple().GetCooldowns()
	if len(cooldowns.GetCooldowns()) == 0 {
		cooldowns = player.Cooldowns
	}
	for _, entry := range cooldowns.GetCooldowns() {
		if entry.GetId() == nil || len(entry.Timings) == 0 {
			continue
		}
		times := make([]string, 0, len(entry.Timings))
		for _, at := range entry.Timings {
			if math.IsNaN(at) || math.IsInf(at, 0) {
				return errors.New("invalid cooldown timing")
			}
			times = append(times, fmt.Sprintf("%.1fs", at))
		}
		scheduled = append(scheduled, &pb.APLListItem{Action: &pb.APLAction{Action: &pb.APLAction_Schedule{
			Schedule: &pb.APLActionSchedule{Schedule: strings.Join(times, ", "), InnerAction: &pb.APLAction{Action: &pb.APLAction_CastSpell{CastSpell: &pb.APLActionCastSpell{SpellId: entry.Id}}}},
		}}})
	}
	rotation.PriorityList = append(scheduled, rotation.PriorityList...)
	player.Rotation = rotation
	return nil
}

func uses(result tutor.Comparison, name string) (casts, uptime float64) {
	for _, action := range result.Actions {
		if action.Name == name {
			casts += action.Casts
			uptime = max(uptime, action.Uptime)
		}
	}
	return
}

func run(ctx context.Context, request *pb.RaidSimRequest, capture bool) (tutor.Comparison, error) {
	if err := ctx.Err(); err != nil {
		return tutor.Comparison{}, err
	}
	signals := simsignals.CreateSignals()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			signals.Abort.Trigger()
		case <-done:
		}
	}()
	request = proto.CloneOf(request)
	if capture {
		request.SimOptions.DebugFirstIteration = true
		// A fixed local label makes the trace independent of imported character names.
		request.Raid.Parties[0].Players[0].Name = timelinePlayer
	}
	result := core.RunSim(request, nil, signals)
	if err := ctx.Err(); err != nil {
		return tutor.Comparison{}, err
	}
	if issue := result.GetError(); issue != nil {
		return tutor.Comparison{}, errors.New(strings.SplitN(issue.GetMessage(), "\n", 2)[0])
	}
	parties := result.GetRaidMetrics().GetParties()
	if len(parties) != 1 || len(parties[0].Players) == 0 || result.IterationsDone <= 0 {
		return tutor.Comparison{}, errors.New("WoWSims returned no rogue metrics")
	}
	unit := parties[0].Players[0]
	iter := float64(result.IterationsDone)
	byName := map[string]tutor.Sample{}
	manual := map[tutor.Entity]bool{}
	for _, action := range unit.Actions {
		id := action.GetId()
		sample := tutor.Sample{SpellID: id.GetSpellId(), ItemID: id.GetItemId(), Name: actionName(id)}
		if sample.Name == "" {
			continue
		}
		for _, target := range action.Targets {
			if target.ManualCasts > 0 {
				manual[tutor.Entity{SpellID: id.GetSpellId(), ItemID: id.GetItemId()}] = true
			}
			sample.Casts += float64(target.ManualCasts) / iter
			sample.DPS += target.Damage / iter / result.AvgIterationDuration
		}
		if sample.ItemID > 0 {
			switch sample.ItemID {
			case tutor.ThistleTeaID:
				sample.LogIDs = append(sample.LogIDs, tutor.RestoreEnergyID)
			case tutor.FrenzyPotionID:
				sample.LogIDs = append(sample.LogIDs, tutor.FrenzySpellID)
			}
			if item := core.GetItemByID(sample.ItemID); item != nil {
				for _, effect := range item.ItemEffects {
					if effect.GetOnUse() != nil && effect.BuffId > 0 {
						sample.LogIDs = append(sample.LogIDs, effect.BuffId)
					}
				}
			}
		}
		for _, spell := range []tutor.Spell{tutor.DeathMark, tutor.Slice, tutor.Rupture, tutor.Garrote, tutor.BloodFury, tutor.Vanish, tutor.Prep} {
			if spell.Matches(sample.SpellID, sample.Name) {
				sample.Name = spell.Name
				break
			}
		}
		prior := byName[sample.Name]
		sample.Casts += prior.Casts
		sample.DPS += prior.DPS
		sample.LogIDs = append(sample.LogIDs, prior.LogIDs...)
		sample.ItemID = max(sample.ItemID, prior.ItemID)
		byName[sample.Name] = sample
	}
	setUp := func(auras []*pb.AuraMetrics, spells ...tutor.Spell) {
		for _, aura := range auras {
			for _, spell := range spells {
				if spell.Matches(aura.Id.GetSpellId(), "") {
					sample := byName[spell.Name]
					sample.Name = spell.Name
					sample.Uptime = max(sample.Uptime, aura.UptimeSecondsAvg)
					byName[spell.Name] = sample
				}
			}
		}
	}
	setUp(unit.Auras, tutor.Slice, tutor.BloodFury)
	for _, target := range result.GetEncounterMetrics().GetTargets() {
		setUp(target.Auras, tutor.DeathMark, tutor.Rupture, tutor.Garrote)
	}
	samples := make([]tutor.Sample, 0, len(byName))
	for _, sample := range byName {
		slices.Sort(sample.LogIDs)
		sample.LogIDs = slices.Compact(sample.LogIDs)
		samples = append(samples, sample)
	}
	dps := unit.GetDps()
	if dps.GetAvg() <= 0 || math.IsNaN(dps.GetAvg()) || math.IsInf(dps.GetAvg(), 0) {
		return tutor.Comparison{}, errors.New("WoWSims produced no damage. Check the gear, talents and APL")
	}
	comparison := tutor.Comparison{DPS: dps.GetAvg(), Spread: dps.GetStdev(), Iterations: int(result.IterationsDone), Actions: samples}

	if values := dps.GetAllValues(); len(values) > 0 && !capture {
		comparison.Values = values
		comparison.Procs = map[int32]bool{}
		for _, aura := range unit.Auras {
			if id := aura.Id.GetSpellId(); id > 0 && aura.UptimeSecondsAvg > 0 {
				comparison.Procs[id] = true
			}
		}

	}
	if capture {
		comparison.FirstIteration = parseTimeline(result.Logs, result.FirstIterationDuration)
		// Completed casts include passive procs such as weapon poisons.
		comparison.FirstIteration.Casts = slices.DeleteFunc(comparison.FirstIteration.Casts, func(c tutor.TimelineCast) bool { return !manual[c.Entity] })
	}
	return comparison, nil
}

func actionName(id *pb.ActionID) string {
	if item := id.GetItemId(); item != 0 {
		if data := core.GetItemByID(item); data != nil {
			return data.Name
		}
		if data := core.GetConsumableByID(item); data.Id != 0 {
			return data.Name
		}
		return fmt.Sprintf("Item %d", item)
	}
	if spell := id.GetSpellId(); spell != 0 {
		if tutor.BloodFury.Matches(spell, "") {
			return tutor.BloodFury.Name
		}
		if found := spelldata.Find(spell); found != nil {
			return found.Name
		}
		return fmt.Sprintf("Spell %d", spell)
	}
	if id.GetOtherId() == pb.OtherAction_OtherActionAttack {
		return "Melee"
	}
	return ""
}

// Match the character sheet used by WoWSims tooltips. Never reuse a mutated
// simulation environment or store player state in the shared catalog.
func (c *Catalog) tooltipPlayer(req *pb.RaidSimRequest, gear core.Equipment) *tutor.TooltipPlayer {
	player := req.Raid.Parties[0].Players[0]
	result := core.ComputeStats(&pb.ComputeStatsRequest{Raid: proto.CloneOf(req.Raid), Encounter: proto.CloneOf(req.Encounter)})
	sheet := result.RaidStats.Parties[0].Players[0]
	profile := &tutor.TooltipPlayer{Stats: sheet.FinalStats.GetStats(), Damage: sheet.DoneMultipliers.GetDamage(), Healing: sheet.DoneMultipliers.GetHealing(), Class: int32(player.Class), Form: sheet.ShapeshiftForm, Talents: map[int32]int{}, Weapons: map[int]tutor.Weapon{}}
	for slot, item := range gear {
		if item.SwingSpeed > 0 {
			profile.Weapons[slot] = tutor.Weapon{Min: item.WeaponDamageMin, Max: item.WeaponDamageMax, Speed: item.SwingSpeed}
		}
	}
	trees := c.descriptions.Talents[strings.ToLower(strings.TrimPrefix(player.Class.String(), "Class"))]
	for i, ranks := range strings.Split(player.TalentsString, "-") {
		if i >= len(trees) {
			break
		}
		for j, rank := range ranks {
			if j < len(trees[i]) && rank > '0' && rank <= '9' {
				profile.Talents[trees[i][j]] = int(rank - '0')
			}
		}
	}
	profile.ProcParents = procParents(profile.Talents)
	return profile
}
