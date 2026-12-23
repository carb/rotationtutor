package forever

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"rotationtutor/internal/versions"

	"github.com/wowsims/forever/assets/database"
	pb "github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/spelldata"
	"github.com/wowsims/forever/sim/core/stats"
)

type Tooltip struct {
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
		Spells map[int32]string
		Items  map[int32][]string
	}
	buffs        map[int32]buffSetting
	byBuff       map[int32]*pb.Consumable
	itemArtwork  map[int32]string
	spellArtwork map[int32]string
	hostedIcons  []string
	spells       map[int32]*pb.IconData
	items        map[int32]*pb.UIItem
	itemIcons    map[int32]*pb.IconData
	consumables  map[int32]*pb.Consumable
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

func (c *Catalog) ItemQuality(id int32) int32 {
	return int32(c.items[id].GetQuality())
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
		if id == 20572 {
			return Tooltip{Name: "Blood Fury", Details: []string{"Orc racial · 2 min cooldown", abilityNotes["Blood Fury"]}}, true
		}
		icon := c.spells[id]
		record := spelldata.Find(id)
		note := c.descriptions.Spells[id]
		if record == spelldata.Nil {
			entry := Tooltip{Name: icon.GetName()}
			if note != "" {
				entry.Details = []string{note}
			}
			return entry, icon != nil || note != ""
		}
		entry := Tooltip{Name: record.Name}
		if record.Rank != "" {
			entry.Details = append(entry.Details, record.Rank)
		}
		if duration := record.Duration(); duration > 0 && duration < 24*time.Hour {
			entry.Details = append(entry.Details, fmt.Sprintf("%g sec base duration", duration.Seconds()))
		}
		if cooldown := max(record.Cooldown(), record.CategoryCooldown()); cooldown > 0 {
			entry.Details = append(entry.Details, fmt.Sprintf("%g sec base cooldown", cooldown.Seconds()))
		}
		if note == "" {
			note = abilityNotes[record.Name]
		}
		if note != "" {
			entry.Details = append(entry.Details, note)
		}
		return entry, true
	}

	if consumable := c.consumables[id]; consumable != nil {
		entry := Tooltip{Name: consumable.Name}
		description := strings.TrimPrefix(consumable.Type.String(), "ConsumableType")
		if description != "Unknown" {
			entry.Details = append(entry.Details, description)
		}
		if id == 7676 {
			entry.Details = append(entry.Details, "Restores 100 energy · 5 min cooldown")
		} else {
			entry.Details = append(entry.Details, itemEffects(consumable.ItemEffects)...)
		}
		if lines := c.descriptions.Items[id]; len(lines) > 0 && id != 7676 {
			entry.Details = append(entry.Details, lines...)
		} else if note := poisonNotes[id]; note != "" {
			entry.Details = append(entry.Details, note)
		}
		return entry, true
	}
	if item := c.items[id]; item != nil {
		details := make([]string, 0)
		if item.Ilvl > 0 {
			details = append(details, fmt.Sprintf("Item level %d", item.Ilvl))
		}
		base := item.ScalingOptions[0]
		if item.WeaponSpeed > 0 {
			details = append(details, fmt.Sprintf("%.0f–%.0f damage · %.2f speed", base.GetWeaponDamageMin(), base.GetWeaponDamageMax(), item.WeaponSpeed))
		}
		for _, id := range slices.Sorted(maps.Keys(base.GetStats())) {
			value := base.Stats[id]
			name := stats.Stat(id).StatName()
			if value != 0 && name != "" {
				details = append(details, fmt.Sprintf("%+g %s", value, name))
			}
		}
		details = append(details, itemEffects(item.ItemEffects)...)
		details = append(details, c.descriptions.Items[id]...)
		if item.SetName != "" {
			details = append(details, item.SetName)
		}
		return Tooltip{Name: item.Name, Quality: int32(item.Quality), Details: details}, true
	}
	icon := c.itemIcons[id]
	return Tooltip{Name: icon.GetName()}, icon != nil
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

var poisonNotes = map[int32]string{
	8928:  "Weapon poison. Deals instant Nature damage on proc.",
	20844: "Weapon poison. Applies a stacking Nature damage effect.",
}
