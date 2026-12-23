//go:build ignore

// Run from scripts/audit-tooltips.mjs. Exercise the production catalog and sheet.
package main

import (
	"context"
	"encoding/json"
	"os"

	"github.com/wowsims/forever/assets/database"

	"rotationtutor/internal/forever"
	"rotationtutor/internal/tutor"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	catalog, err := forever.NewCatalog()
	check(err)
	engine, err := forever.NewEngine(catalog)
	check(err)
	export, err := os.ReadFile("testdata/rogue.json")
	check(err)
	model, err := engine.Compare(context.Background(), tutor.Input{FromReport: true, Export: export, Duration: 60, Options: tutor.Options{Iterations: 10, Slice: "auto"}})
	check(err)
	out := json.NewEncoder(os.Stdout)
	check(out.Encode(model.TooltipPlayer))
	db := database.Load()
	var extra struct{ Items, Spells map[int32]json.RawMessage }
	raw, err := os.ReadFile("internal/forever/descriptions_gen.json")
	check(err)
	check(json.Unmarshal(raw, &extra))
	write := func(group, kind string, id int32) {
		tip, _ := catalog.Tooltip(kind, id)
		check(out.Encode([]any{group, id, tip}))
	}
	items := map[int32]bool{}
	for _, row := range db.Items {
		items[row.Id] = true
	}
	for _, row := range db.ItemIcons {
		items[row.Id] = true
	}
	for id := range items {
		delete(extra.Items, id)
		write("Items", "item", id)
	}
	for _, row := range db.SpellIcons {
		delete(extra.Spells, row.Id)
		write("Spells", "spell", row.Id)
	}
	for _, row := range db.Enchants {
		label, spell := catalog.Enchant(row.EffectId)
		tip, _ := catalog.Tooltip("spell", spell)
		if spell == 0 && label != "" {
			tip.Details = []string{label}
		}
		tip.Name = row.Name
		check(out.Encode([]any{"Enchant sources", row.EffectId, tip}))
	}
	for id := range extra.Items {
		write("Extra items", "item", id)
	}
	for id := range extra.Spells {
		write("Extra spells", "spell", id)
	}
}
