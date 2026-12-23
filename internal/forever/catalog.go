package forever

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"rotationtutor/internal/versions"

	"github.com/wowsims/forever/assets/database"
	pb "github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/spelldata"
	"github.com/wowsims/forever/sim/core/stats"
)

type spellText struct {
	Name        string            `json:"n,omitempty"`
	Rank        string            `json:"r,omitempty"`
	Header      json.RawMessage   `json:"h,omitempty"`
	Description json.RawMessage   `json:"d,omitempty"`
	Aura        json.RawMessage   `json:"a,omitempty"`
	Ranks       []json.RawMessage `json:"x,omitempty"`
}
type itemText struct {
	Name     string    `json:"n"`
	Quality  int32     `json:"q"`
	Level    int32     `json:"l"`
	Required int32     `json:"r"`
	Subclass string    `json:"t"`
	Flavor   string    `json:"f"`
	Effects  [][]int32 `json:"e"`
}
type TooltipEffect struct {
	Trigger  int32     `json:"trigger"`
	Cooldown int32     `json:"cooldown,omitempty"`
	Spell    spellText `json:"spell"`
}
type Tooltip struct {
	Spell   *spellText      `json:"spell,omitempty"`
	Effects []TooltipEffect `json:"effects,omitempty"`
	Flavor  string          `json:"flavor,omitempty"`

	Name    string   `json:"name"`
	Quality int32    `json:"quality,omitempty"`
	Details []string `json:"details,omitempty"`
}

//go:embed icon-catalog.json
var iconCatalogData []byte

func (*Catalog) CompareVersion(log versions.Log) *versions.Comparison {
	comparison := snapshot.Compare(log)
	return &comparison
}

//go:embed descriptions_gen.json
var descriptionsData []byte

type Catalog struct {
	descriptions struct {
		Spells   map[int32]spellText
		Items    map[int32]itemText
		Enchants map[int32]string
		Talents  map[string][][]int32
	}
	enchantSpells map[int32]int32
	enchantStats  map[int32]string
	buffs         map[int32]buffSetting
	byBuff        map[int32]*pb.Consumable
	itemArtwork   map[int32]string
	spellArtwork  map[int32]string
	hostedIcons   []string
	spells        map[int32]*pb.IconData
	items         map[int32]*pb.UIItem
	itemIcons     map[int32]*pb.IconData
	consumables   map[int32]*pb.Consumable
}

func NewCatalog() (*Catalog, error) {
	data := database.Load()
	var icons struct {
		Item   map[string][]int32 `json:"item"`
		Spell  map[string][]int32 `json:"spell"`
		Hosted []string           `json:"hosted"`
	}
	if err := json.Unmarshal(iconCatalogData, &icons); err != nil {
		return nil, fmt.Errorf("read icon catalog: %w", err)
	}
	catalog := &Catalog{
		itemArtwork:  indexArtwork(icons.Item),
		spellArtwork: indexArtwork(icons.Spell),
		hostedIcons:  icons.Hosted,
		spells:       make(map[int32]*pb.IconData, len(data.SpellIcons)),
		items:        make(map[int32]*pb.UIItem, len(data.Items)),
		itemIcons:    make(map[int32]*pb.IconData, len(data.ItemIcons)),
		consumables:  make(map[int32]*pb.Consumable, len(data.Consumables)),
	}

	if err := json.Unmarshal(descriptionsData, &catalog.descriptions); err != nil {
		return nil, fmt.Errorf("read tooltip descriptions: %w", err)
	}
	for _, spell := range data.SpellIcons {
		catalog.spells[spell.Id] = spell
	}
	for _, item := range data.Items {
		catalog.items[item.Id] = item
	}
	for _, icon := range data.ItemIcons {
		catalog.itemIcons[icon.Id] = icon
	}
	for _, item := range data.Consumables {
		catalog.consumables[item.Id] = item
	}
	catalog.enchantSpells = map[int32]int32{}
	catalog.enchantStats = map[int32]string{}
	for _, row := range data.Enchants {
		catalog.enchantStats[row.EffectId] = strings.Join(conditionalStats(row.UnitStats, ""), " · ")
		for _, id := range row.ApplySpellIds {
			apply := catalog.descriptions.Spells[id]
			if len(apply.Description) == 0 {
				continue
			}
			catalog.enchantSpells[row.EffectId] = id
			// Some enchant procs carry only a name. Their application spell
			// supplies the effect description, while the original ID stays intact.
			if proc, ok := catalog.descriptions.Spells[row.SpellId]; ok && len(proc.Description) == 0 && len(proc.Aura) == 0 {
				proc.Description = apply.Description
				catalog.descriptions.Spells[row.SpellId] = proc
			}
			break
		}
	}
	catalog.buffs = indexBuffs()
	catalog.byBuff = indexConsumables(data.Consumables)
	return catalog, nil
}

func indexArtwork(groups map[string][]int32) map[int32]string {
	index := make(map[int32]string)
	for icon, ids := range groups {
		for _, id := range ids {
			index[id] = icon
		}
	}
	return index
}

func (c *Catalog) Icon(kind string, id int32) string {
	if kind == "spell" {
		if icon := c.spellArtwork[id]; icon != "" {
			return icon
		}
		return c.spells[id].GetIcon()
	}
	if icon := c.itemArtwork[id]; icon != "" {
		return icon
	}
	if item := c.items[id]; item != nil && item.Icon != "" {
		return item.Icon
	}
	return c.itemIcons[id].GetIcon()
}

func (c *Catalog) Enchant(id int32) (string, int32) {
	if spell := c.enchantSpells[id]; spell != 0 {
		return c.descriptions.Enchants[id], spell
	}
	if text := c.enchantStats[id]; text != "" {
		return text, 0
	}
	return c.descriptions.Enchants[id], 0
}

func (c *Catalog) HostsIcon(icon string) bool {
	_, found := slices.BinarySearch(c.hostedIcons, icon)
	return found
}

// IconFallback returns a bundled gear slot image when the item has no usable icon.
func (c *Catalog) IconFallback(kind string, id int32) string {
	if kind == "item" {
		if item := c.items[id]; item != nil {
			slot := itemIconSlots[item.Type]
			if item.HandType == pb.HandType_HandTypeOffHand {
				slot = "offhand"
			}
			if slot != "" {
				return "slots/" + slot
			}
		}
	}
	return "inv_misc_questionmark"
}

var itemIconSlots = map[pb.ItemType]string{
	pb.ItemType_ItemTypeHead:     "head",
	pb.ItemType_ItemTypeNeck:     "neck",
	pb.ItemType_ItemTypeShoulder: "shoulders",
	pb.ItemType_ItemTypeChest:    "chest",
	pb.ItemType_ItemTypeWrist:    "wrists",
	pb.ItemType_ItemTypeHands:    "hands",
	pb.ItemType_ItemTypeWaist:    "waist",
	pb.ItemType_ItemTypeLegs:     "legs",
	pb.ItemType_ItemTypeFeet:     "feet",
	pb.ItemType_ItemTypeFinger:   "finger",
	pb.ItemType_ItemTypeTrinket:  "trinket",
	pb.ItemType_ItemTypeWeapon:   "mainhand",
	pb.ItemType_ItemTypeRanged:   "ranged",
}

func (c *Catalog) Tooltip(kind string, id int32) (Tooltip, bool) {
	if kind == "spell" {
		spell := c.descriptions.Spells[id]
		entry := Tooltip{Name: spell.Name, Spell: &spell}
		record := spelldata.Find(id)
		if record != spelldata.Nil {
			if entry.Name == "" {
				entry.Name = record.Name
			}
			if spell.Rank == "" {
				spell.Rank = record.Rank
			}
			if d := record.Duration(); d > 0 && d < 24*time.Hour {
				entry.Details = append(entry.Details, fmt.Sprintf("%g sec base duration", d.Seconds()))
			}
			if cd := max(record.Cooldown(), record.CategoryCooldown()); len(spell.Header) == 0 && cd > 0 {
				entry.Details = append(entry.Details, fmt.Sprintf("%g sec base cooldown", cd.Seconds()))
			}
		}
		if entry.Name == "" {
			entry.Name = c.spells[id].GetName()
		}
		if id == 20572 {
			spell.Rank = "Orc racial"
		}
		if len(spell.Description) == 0 && len(spell.Aura) == 0 {
			if note := abilityNotes[entry.Name]; note != "" {
				entry.Details = append(entry.Details, note)
			}
		}
		return entry, entry.Name != ""
	}
	if kind != "item" {
		return Tooltip{}, false
	}
	row := c.descriptions.Items[id]
	entry := Tooltip{Name: row.Name, Quality: row.Quality, Flavor: row.Flavor}
	for _, effect := range row.Effects {
		if len(effect) < 3 {
			continue
		}
		spell := c.descriptions.Spells[effect[1]]
		if spell.Name != "" {
			entry.Effects = append(entry.Effects, TooltipEffect{Trigger: effect[0], Cooldown: effect[2], Spell: spell})
		}
	}
	if consumable := c.consumables[id]; consumable != nil {
		entry.Name = consumable.Name
		description := strings.TrimPrefix(consumable.Type.String(), "ConsumableType")
		if description != "Unknown" {
			entry.Details = append(entry.Details, description)
		}
		if len(entry.Effects) == 0 {
			entry.Details = append(entry.Details, itemEffects(consumable.ItemEffects)...)
		}
		return entry, true
	}
	if item := c.items[id]; item != nil {
		details := make([]string, 0)
		base := item.ScalingOptions[0]
		if level := max(item.Ilvl, base.GetIlvl()); level > 0 {
			details = append(details, fmt.Sprintf("Item level %d", level))
		}
		if item.ReqLvl > 0 {
			details = append(details, fmt.Sprintf("Requires level %d", item.ReqLvl))
		}
		if len(item.RandomSuffixOptions) > 0 {
			details = append(details, "Random enchantment")
		}
		if item.WeaponSpeed > 0 {
			details = append(details, fmt.Sprintf("%.0f–%.0f damage · %.2f speed", base.GetWeaponDamageMin(), base.GetWeaponDamageMax(), item.WeaponSpeed))
		}
		for _, id := range slices.Sorted(maps.Keys(base.GetStats())) {
			value := base.Stats[id]
			if value != 0 {
				details = append(details, statLine(int(id), value))
			}
		}
		for _, group := range base.GetMobTypeStats() {
			var names []string
			for _, mob := range group.MobTypes {
				names = append(names, strings.TrimPrefix(mob.String(), "MobType"))
			}
			details = append(details, conditionalStats(group.UnitStats, strings.Join(names, ", "))...)
		}
		for _, area := range base.GetAreaStats() {
			details = append(details, conditionalStats(area.UnitStats, strings.TrimPrefix(area.AreaType.String(), "AreaType"))...)
		}
		if len(entry.Effects) == 0 {
			details = append(details, itemEffects(item.ItemEffects)...)
		}
		if item.SetName != "" {
			details = append(details, item.SetName)
		}
		entry.Name, entry.Quality, entry.Details = item.Name, int32(item.Quality), details
		return entry, true
	}
	if entry.Name == "" {
		entry.Name = c.itemIcons[id].GetName()
	}
	if row.Level > 0 {
		entry.Details = append(entry.Details, fmt.Sprintf("Item level %d", row.Level))
	}
	if row.Subclass != "" {
		entry.Details = append(entry.Details, row.Subclass)
	}
	if row.Required > 0 {
		entry.Details = append(entry.Details, fmt.Sprintf("Requires level %d", row.Required))
	}
	return entry, entry.Name != ""
}

var statWords = regexp.MustCompile(`([a-z])([A-Z])`)

func statLine(id int, value float64) string {
	name := stats.Stat(id).StatName()
	if strings.HasSuffix(name, "Percent") {
		return fmt.Sprintf("%+g%% %s", value, statWords.ReplaceAllString(strings.TrimSuffix(name, "Percent"), "$1 $2"))
	}
	return fmt.Sprintf("%+g %s", value, statWords.ReplaceAllString(name, "$1 $2"))
}

func conditionalStats(unit *pb.UnitStats, scope string) []string {
	var details []string
	for id, value := range unit.GetStats() {
		if value != 0 {
			line := statLine(id, value)
			if scope != "" {
				line += " (" + scope + ")"
			}
			details = append(details, line)
		}
	}
	return details
}

func itemEffects(effects []*pb.ItemEffect) []string {
	var details []string
	for _, effect := range effects {
		name := effect.BuffName
		if name == "" {
			if record := spelldata.Find(effect.BuffId); record != spelldata.Nil {
				name = record.Name
			}
		}
		if name == "" {
			continue
		}
		if effect.EffectDurationMs > 0 {
			name += fmt.Sprintf(" · %g sec", float64(effect.EffectDurationMs)/1000)
		}
		if use := effect.GetOnUse(); use != nil {
			name = "Use · " + name
			if cooldown := max(use.CooldownMs, use.CategoryCooldownMs); cooldown > 0 {
				name += fmt.Sprintf(" · %g sec cooldown", float64(cooldown)/1000)
			}
		}
		details = append(details, name)
	}
	return details
}

var abilityNotes = map[string]string{
	"Death Mark":     "Stores damage dealt while the mark is active. Garrote and Rupture contribute at double the rate.",
	"Slice and Dice": "Increases melee attack speed. Duration scales with combo points.",
	"Garrote":        "Bleed applied from stealth.",
	"Rupture":        "Bleed finisher. Duration and damage scale with combo points.",
	"Blood Fury":     "Increases attack power and spell power by 10% for 15 sec.",
	"Sunder Armor":   "Reduces armor. Stacks up to five times.",
	"Hemorrhage":     "Increases the target’s Garrote and Rupture damage taken from this rogue.",
}
