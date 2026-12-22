package forever

import (
	"maps"
	"slices"
	"testing"

	"github.com/wowsims/forever/assets/database"
)

func TestDatabaseIconCoverage(t *testing.T) {
	catalog, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	data := database.Load()
	missing := make(map[int32]bool)
	checkItem := func(id int32) {
		if icon := catalog.Icon("item", id); icon == "" || icon == "inv_misc_questionmark" {
			missing[id] = true
		}
	}
	for _, item := range data.Items {
		checkItem(item.Id)
	}
	for _, item := range data.ItemIcons {
		checkItem(item.Id)
	}
	for _, item := range data.Consumables {
		checkItem(item.Id)
	}
	if got, want := slices.Sorted(maps.Keys(missing)), []int32{253884, 276719, 276721, 276725}; !slices.Equal(got, want) {
		t.Errorf("unresolved item icons %v, expected %v", got, want)
	}
	for _, spell := range data.SpellIcons {
		if icon := catalog.Icon("spell", spell.Id); icon == "" || icon == "inv_misc_questionmark" {
			t.Errorf("spell %d %q has no real icon", spell.Id, spell.Name)
		}
	}
}
