// Package combatlog reads the on-disk WoW event format.
package combatlog

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"rotationtutor/internal/effects"
	"rotationtutor/internal/versions"
)

type Unit struct {
	NPCID int32  `json:"npcId,omitempty"`
	GUID  string `json:"guid"`
	Name  string `json:"name"`
}

type Encounter struct {
	Log           versions.Log         `json:"log"`
	Compatibility *versions.Comparison `json:"compatibility,omitempty"`
	Index         int                  `json:"index"`
	Name          string               `json:"name"`
	Seconds       float64              `json:"seconds"`
	Kill          bool                 `json:"kill"`
	InferredEnd   bool                 `json:"inferredEnd,omitempty"`
	Players       []Unit               `json:"players"`
	Targets       []Unit               `json:"targets"`
}

type Event struct {
	AttackPower int
	Outcome     string
	Gain        int
	At          time.Duration
	Kind        string
	Source      string
	Target      string
	ID          int32
	Name        string
	Amount      float64
	Stacks      int
	Aura        string
	// Melee misses retain their outcome so the report can distinguish parries.
	Miss string
	// Item/energy fields in the advanced block describe the info GUID.
	InfoGUID          string
	Energy, MaxEnergy int
	PowerName         string
	GainResource      string
	Power, MaxPower   int
	Points, MaxPoints int
}

type Pull struct {
	Prepull    []effects.Window
	FromReport bool
	RaidHints  []int32
	Encounter
	Events   []Event
	Dropped  int
	Advanced bool
	Player   Unit
}

type Reader struct{ durations effects.Durations }

func NewReader(d effects.Durations) *Reader { return &Reader{durations: d} }

func (*Reader) List(ctx context.Context, input io.Reader) ([]Encounter, error) {
	var encounters []Encounter
	err := scan(ctx, input, 0, "", func(p Pull) bool {
		if p.Seconds > 0 && len(p.Players) > 0 {
			encounters = append(encounters, p.Encounter)
		}
		return true
	})
	if err == nil && len(encounters) == 0 {
		err = errors.New("no complete encounters with player activity found in this log")
	}
	return encounters, err
}

func (r *Reader) Read(ctx context.Context, input io.Reader, index int, player string) (Pull, error) {
	var pull Pull
	err := scan(ctx, input, index, player, func(p Pull) bool {
		pull = p
		return false
	})
	switch {
	case err != nil:
		return Pull{}, err
	case pull.Index == 0:
		return Pull{}, errors.New("the selected encounter is missing or incomplete")
	case pull.Player.GUID == "":
		return Pull{}, errors.New("the selected player is missing from this encounter")
	case pull.Seconds < 1 || pull.Seconds > 3600:
		return Pull{}, errors.New("the encounter must be between 1 second and 1 hour")
	default:
		if r.durations != nil {
			reconstructBuffs(&pull, r.durations)
		}
		return pull, nil
	}
}

type record struct {
	hasYear bool
	at      time.Time
	row     []string
}

func readRecord(line []byte) (record, bool) {
	line = bytes.TrimPrefix(line, []byte{0xef, 0xbb, 0xbf})
	stamp, payload, ok := bytes.Cut(line, []byte("  "))
	if !ok {
		stamp, payload, ok = bytes.Cut(line, []byte("\t"))
	}
	if !ok {
		return record{}, false
	}
	// Logs may include a year and an offset. Pull-relative time uses the written clock.
	parts := strings.Fields(string(stamp))
	if len(parts) < 2 {
		return record{}, false
	}
	date, clock := parts[0], parts[1]
	if dot := strings.IndexByte(clock, '.'); dot >= 0 && strings.Count(date, "/") == 2 && len(clock) > dot+4 {
		// Forever writes three fractional digits followed by a timezone
		// offset, with no sign for positive offsets.
		clock = clock[:dot+4]
	}
	layout := "1/2"
	hasYear := strings.Count(date, "/") == 2
	if hasYear {
		layout = "1/2/2006"
	} else {
		date += "/2000"
		layout += "/2006"
	}
	at, err := time.Parse(layout+" 15:04:05", date+" "+clock)
	if err != nil {
		return record{}, false
	}
	csvReader := csv.NewReader(bytes.NewReader(bytes.TrimSpace(payload)))
	csvReader.TrimLeadingSpace = true
	csvReader.LazyQuotes = true
	fields, err := csvReader.Read()
	return record{at: at, row: fields, hasYear: hasYear}, err == nil && len(fields) > 0
}

func scan(ctx context.Context, input io.Reader, chosen int, player string, receive func(Pull) bool) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	var pull Pull
	var start, lastHostile, quietEnd time.Time
	var encounterID, build string
	var players, targets map[string]Unit
	index := 0
	modern := false
	finish := func(at time.Time, kill, inferred bool) bool {
		if (chosen != 0 && index != chosen) || at.IsZero() {
			return true
		}
		pull.Seconds = relative(start, at).Seconds()
		pull.Kill, pull.InferredEnd = kill, inferred
		pull.Players, pull.Targets = orderedUnits(players), orderedUnits(targets)
		pull.Player = players[player]
		return receive(pull)
	}
	fallback := func() bool {
		if start.IsZero() {
			return true
		}
		if quietEnd.IsZero() {
			return finish(lastHostile, false, true)
		}
		return finish(quietEnd, false, true)
	}
	// Keep recent pre-pull buffs on the selected player. A rolling window preserves
	// evidence for auras already active at the pull without caching the raid.
	var prepull []record
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		rec, ok := readRecord(scanner.Bytes())
		if !ok {
			continue
		}
		row := rec.row
		event := row[0]
		switch event {
		case "ENCOUNTER_START":
			if len(row) < 3 {
				continue
			}
			if !fallback() {
				return nil
			}
			index++
			lastHostile, quietEnd = time.Time{}, time.Time{}
			start, encounterID = rec.at, row[1]
			pull = Pull{Encounter: Encounter{Index: index, Name: row[2], Log: versions.Log{Build: build}}}
			if rec.hasYear {
				pull.Log.Date = rec.at.Format(time.DateOnly)
			}
			players, targets = map[string]Unit{}, map[string]Unit{}
			if index == chosen {
				for _, entry := range prepull {
					at := relative(start, entry.at)
					if at <= 0 {
						e, _, valid := parseEvent(entry.row, at, modern)
						if valid {
							pull.Events = append(pull.Events, e)
						}
					}
				}
			}
		case "ENCOUNTER_END":
			if start.IsZero() || len(row) < 6 || row[1] != encounterID {
				continue
			}
			if !finish(rec.at, row[5] == "1", false) {
				return nil
			}
			start = time.Time{}
		case "COMBAT_LOG_VERSION":
			if !fallback() {
				return nil
			}
			if len(row) >= 2 {
				version, _ := strconv.Atoi(row[1])
				modern = version >= 22
			}
			// The parser format number is independent of the game patch.
			build = ""
			for i := 2; i+1 < len(row); i++ {
				if row[i] == "BUILD_VERSION" {
					build = versions.Build(row[i+1])
					break
				}
			}
			// A new log segment invalidates pre-pull aura history.
			prepull = nil
			start = time.Time{}
		case "ZONE_CHANGE":
			if !fallback() {
				return nil
			}
			prepull = nil
			start = time.Time{}
		default:
			if len(row) < 9 {
				continue
			}
			if chosen > index && row[5] == player && (strings.HasPrefix(event, "SPELL_AURA_") || event == "UNIT_DIED") {
				if len(prepull) >= 4096 {
					prepull = append([]record(nil), prepull[2048:]...)
				}
				prepull = append(prepull, rec)
			}
			if start.IsZero() || (chosen != 0 && index != chosen) {
				continue
			}
			if (amountRow(event) || strings.HasSuffix(event, "_MISSED")) &&
				((IsEnemy(row[5]) && strings.HasPrefix(row[1], "Player-")) || (IsEnemy(row[1]) && strings.HasPrefix(row[5], "Player-"))) {
				if !lastHostile.IsZero() && quietEnd.IsZero() && relative(lastHostile, rec.at) > 30*time.Second {
					quietEnd = lastHostile
				}
				lastHostile = rec.at
			}
			if amountRow(event) || event == "SPELL_CAST_SUCCESS" || event == "SWING_MISSED" {
				if strings.HasPrefix(row[1], "Player-") && row[2] != "" {
					players[row[1]] = Unit{GUID: row[1], Name: row[2]}
				}
				if IsEnemy(row[5]) && row[6] != "" && amountRow(event) {
					targets[row[5]] = Unit{GUID: row[5], Name: row[6]}
				}
			}
			if chosen == 0 {
				continue
			}
			if row[1] != player && row[5] != player && !(IsEnemy(row[5]) && strings.HasPrefix(event, "SPELL_AURA_")) {
				continue
			}
			e, advanced, valid := parseEvent(row, relative(start, rec.at), modern)
			if !valid {
				if amountRow(event) && row[1] == player {
					pull.Dropped++
				}
				continue
			}
			if len(pull.Events) >= 500000 {
				return errors.New("too many events in the selected encounter")
			}
			pull.Advanced = pull.Advanced || advanced
			pull.Events = append(pull.Events, e)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read combat log: %w", err)
	}
	fallback()
	return ctx.Err()
}

func orderedUnits(units map[string]Unit) []Unit {
	result := make([]Unit, 0, len(units))
	for _, unit := range units {
		result = append(result, unit)
	}
	slices.SortFunc(result, func(a, b Unit) int {
		if n := strings.Compare(a.Name, b.Name); n != 0 {
			return n
		}
		return strings.Compare(a.GUID, b.GUID)
	})
	return result
}

func relative(start, at time.Time) time.Duration {
	if start.Month() == time.December && at.Month() == time.January && start.Year() == at.Year() {
		at = at.AddDate(1, 0, 0)
	}
	if at.Month() == time.December && start.Month() == time.January && start.Year() == at.Year() {
		at = at.AddDate(-1, 0, 0)
	}
	return at.Sub(start)
}

func IsEnemy(guid string) bool {
	return strings.HasPrefix(guid, "Creature-") || strings.HasPrefix(guid, "Vehicle-")
}

func amountRow(kind string) bool {
	switch kind {
	case "SWING_DAMAGE", "SPELL_DAMAGE", "SPELL_PERIODIC_DAMAGE", "RANGE_DAMAGE", "DAMAGE_SHIELD", "DAMAGE_SPLIT", "SPELL_BUILDING_DAMAGE":
		return true
	}
	return false
}

func parseEvent(row []string, at time.Duration, modern bool) (Event, bool, bool) {
	if len(row) < 9 {
		return Event{}, false, false
	}
	e := Event{At: at, Kind: row[0], Source: row[1], Target: row[5]}
	prefix := 9
	switch {
	case strings.HasPrefix(e.Kind, "SWING_"):
		e.Name = "Melee"
	default:
		if len(row) >= 12 {
			id, _ := strconv.ParseInt(row[9], 10, 32)
			e.ID, e.Name = int32(id), row[10]
			prefix = 12
		}
	}
	if amountRow(e.Kind) {
		advanced := false
		amountIndex, overkillOffset := prefix, 1
		if modern {
			overkillOffset = 2
		}
		// The advanced block begins with the GUID of the unit it describes.
		// Classic layouts have 16 or 17 fields. Newer layouts have 19.
		if len(row) >= prefix+25 {
			for _, width := range []int{19, 17, 16} {
				offset := prefix + width
				if !validAdvancedSuffix(row, offset) {
					continue
				}
				amountIndex, overkillOffset, advanced = offset, 2, true
				break
			}
			if !advanced {
				return e, false, false
			}
		}
		if len(row) < amountIndex+overkillOffset+2 {
			return e, false, false
		}
		amount, amountErr := strconv.ParseInt(row[amountIndex], 10, 64)
		overkill, overkillErr := strconv.ParseInt(row[amountIndex+overkillOffset], 10, 64)
		if amountErr != nil || overkillErr != nil || amount < 0 {
			return e, false, false
		}
		e.Amount = float64(max(0, amount-max(0, overkill)))
		if advanced {
			readPower(&e, row, prefix, amountIndex-prefix)
		}
		return e, advanced, true
	}

	switch e.Kind {
	case "SPELL_ENERGIZE", "SPELL_PERIODIC_ENERGIZE":
		// Modern suffix: amount, over-energize, power type, [alternate power].
		if prefix != 12 {
			return e, false, false
		}
		width := 0
		for _, n := range []int{19, 17, 16} {
			if len(row)-prefix == n+4 || len(row)-prefix == n+3 {
				width = n
				break
			}
		}
		offset := prefix + width
		if !modern || len(row) < offset+3 || len(row) > offset+4 {
			return e, false, false
		}
		if width > 0 {
			readPower(&e, row, prefix, width)
		}
		gain, err := strconv.Atoi(row[offset])
		waste, err2 := strconv.Atoi(row[offset+1])
		kind, typeErr := strconv.Atoi(row[offset+2])
		name := ResourceName(kind)
		if typeErr != nil || name == "" || err != nil || err2 != nil || gain <= 0 || waste < 0 {
			return e, false, false
		}
		e.Kind, e.Gain, e.GainResource = "RESOURCE_GAIN", max(0, gain-waste), name
		return e, width > 0, true
	case "UNIT_DIED", "UNIT_DESTROYED":
		return e, false, true
	case "SPELL_CAST_SUCCESS":
		width := len(row) - prefix
		if width == 19 || width == 17 || width == 16 {
			readPower(&e, row, prefix, width)
			return e, true, true
		}
		return e, false, true
	case "SWING_MISSED", "SPELL_MISSED", "RANGE_MISSED":
		if len(row) <= prefix {
			return e, false, false
		}
		e.Miss = row[prefix]
		return e, false, true
	case "SPELL_AURA_APPLIED", "SPELL_AURA_REFRESH", "SPELL_AURA_REMOVED", "SPELL_AURA_APPLIED_DOSE", "SPELL_AURA_REMOVED_DOSE":
		if e.ID == 0 || len(row) <= 12 {
			return e, false, false
		}
		e.Aura = row[12]
		if len(row) > 13 {
			e.Stacks, _ = strconv.Atoi(row[13])
		}
		return e, false, true
	}
	return e, false, false
}

func validAdvancedSuffix(row []string, offset int) bool {
	// The damage suffix ends with three boolean markers and can have trailing
	// hand / damage classification fields. Checking the school also avoids
	// mistaking the advanced position or level fields for damage.
	if n := len(row) - offset; n < 10 || n > 12 {
		return false
	}
	school, err := strconv.ParseInt(row[offset+3], 0, 16)
	if err != nil || school < 1 || school > 127 {
		return false
	}
	for _, field := range row[offset+7 : offset+10] {
		switch field {
		case "nil", "", "0", "1", "true", "false":
		default:
			return false
		}
	}
	return true
}

func readPower(e *Event, row []string, prefix, width int) {
	e.InfoGUID = row[prefix]
	power := prefix + 7
	if width == 19 {
		power = prefix + 10
	}
	kind, err := strconv.Atoi(row[power])
	if err != nil {
		return
	}
	e.PowerName = ResourceName(kind)
	if e.PowerName == "" {
		return
	}
	current, err := strconv.Atoi(row[power+1])
	maximum, maxErr := strconv.Atoi(row[power+2])
	if err != nil || maxErr != nil || maximum <= 0 || current < 0 || current > maximum {
		return
	}
	if (e.PowerName == "Energy" || e.PowerName == "Rage") && maximum > 200 && maximum%10 == 0 {
		current /= 10
		maximum /= 10
	}
	e.Power, e.MaxPower = current, maximum
	if e.PowerName == "Energy" {
		e.Energy, e.MaxEnergy = current, maximum
	}
}

func ResourceName(kind int) string {
	switch kind {
	case 0:
		return "Mana"
	case 1:
		return "Rage"
	case 3:
		return "Energy"
	case 4:
		return "CP"
	default:
		return ""
	}
}
