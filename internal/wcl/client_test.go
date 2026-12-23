package wcl

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fixedDuration time.Duration

func (d fixedDuration) Duration(int32) time.Duration { return time.Duration(d) }
func TestImport(t *testing.T) {
	calls := 0
	c := NewClient(fixedDuration(5 * time.Minute))
	c.credentials = func() (credentials, error) { return credentials{"id", "secret"}, nil }
	c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		var body string
		if req.URL.Host != "www.warcraftlogs.com" {
			t.Fatal("unexpected destination")
		}
		if calls == 1 {
			id, secret, ok := req.BasicAuth()
			if !ok || id != "id" || secret != "secret" || req.URL.Path != "/oauth/token" {
				t.Fatal("invalid token request")
			}
			body = `{"access_token":"test-token"}`
		} else {
			if req.Header.Get("Authorization") != "Bearer test-token" {
				t.Fatal("missing bearer token")
			}
			var input struct {
				Variables struct {
					Code         string
					Fight, Start int
				}
			}
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			if (calls != 5 && input.Variables.Fight != 2) || input.Variables.Code != "1234567890abcdef" {
				t.Fatal("incorrect fight selection")
			}
			switch calls {
			case 2:
				body = `{"startTime":1797465599000,"fights":[{"id":2,"name":"Boss","startTime":5000,"endTime":15000,"friendlyPlayers":[10,11],"enemyNPCs":[{"id":6}]}],"masterData":{"actors":[{"id":11,"type":"Player","subType":"Shaman"},{"id":10,"name":"Test","type":"Player","subType":"Rogue"},{"id":6,"name":"Boss","type":"NPC","gameID":259867}],"abilities":[{"gameID":1252559,"name":"Potion of Beast Slaying"},{"gameID":10442,"name":"Strength of Earth Totem"},{"gameID":11551,"name":"Battle Shout"},{"gameID":11275,"name":"Rupture (Rank 6)"}]}}`
			case 3:
				if input.Variables.Start != 5000 {
					t.Fatal("wrong start")
				}
				body = `{"events":{"data":[{"type":"combatantinfo","sourceID":10,"expansion":"forever","talentTree":[{"id":130451,"rank":5},{"id":137864,"rank":1}],"gear":[{"id":1},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":9},{"id":10,"permanentEnchant":1900}]},{"timestamp":6000,"sourceID":10,"targetID":6,"type":"cast","abilityGameID":11275,"classResources":[{"type":3,"amount":75,"max":100},{"type":4,"amount":5,"max":5}]}],"nextPageTimestamp":7000}}`
			case 4:
				if input.Variables.Start != 7000 {
					t.Fatal("missed continuation")
				}
				body = `{"events":{"data":[{"timestamp":7200,"sourceID":11,"targetID":6,"type":"applydebuff","abilityGameID":11597},{"timestamp":8000,"sourceID":10,"targetID":6,"type":"damage","abilityGameID":11275,"tick":true,"amount":240},{"timestamp":8500,"sourceID":10,"targetID":10,"type":"cast","abilityGameID":1259812}],"nextPageTimestamp":null}}`
			case 5:
				body = `{"deaths":{"data":[]},"events":{"data":[{"timestamp":168000,"type":"removebuff","sourceID":11,"targetID":11,"abilityGameID":1252559},{"timestamp":169315,"type":"removebuff","sourceID":10,"targetID":10,"abilityGameID":1252559}]}}`
			default:
				t.Fatal("unexpected request")
			}
			body = fmt.Sprintf(`{"data":{"reportData":{"report":%s}}}`, body)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	data, err := c.Import(context.Background(), "https://forever.warcraftlogs.com/reports/1234567890abcdef?fight=2&position=13678&type=damage-done&source=10&view=timeline")
	if err != nil {
		t.Fatal(err)
	}
	if log := data.Encounter.Log; log.Build != "" || !log.UTC || log.Date != "2026-12-17" {
		t.Fatal(log)
	}
	if data.Player != "Player-WCL-10" || len(data.Encounter.Players) != 1 || data.Encounter.Seconds != 10 || data.Gear[data.Player][14].Enchant != 1900 || data.Talents[data.Player] != "005--000000000000000001" {
		t.Fatal("wrong build or fight", data)
	}
	if data.Races[data.Player] != "Gnome" || data.Encounter.Targets[0].NPCID != 259867 || len(data.RaidHints) != 1 || data.RaidHints[0] != 10442 {
		t.Fatal("wrong race, target or raid candidates", data)
	}
	if events := data.Prepull[data.Player]; len(data.Prepull) != 1 || len(events) != 1 || events[0].End.Milliseconds() != 164315 {
		t.Fatal(data.Prepull)
	}
	if len(data.Events) != 4 || data.Events[0].Energy != 75 || data.Events[0].Points != 5 || data.Events[0].Name != "Rupture" || data.Events[1].Aura != "DEBUFF" || data.Events[2].Amount != 240 || data.Events[2].At.Seconds() != 3 {
		t.Fatal(data.Events)
	}
}
func TestRejectInvalidLinks(t *testing.T) {
	for _, raw := range []string{"https://forever.warcraftlogs.com.evil.example/reports/1234567890abcdef?fight=2", "https://forever.warcraftlogs.com/reports/1234567890abcdef?fight=all"} {
		if _, err := parseLink(raw); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestAttackPowerAndResources(t *testing.T) {
	b := builder{result: &Import{}, rogues: map[int]bool{10: true}, targets: map[string]bool{}, enemies: map[int]string{6: "Boss"}}
	b.add(event{SourceID: 10, TargetID: 6, Type: "cast", AbilityGameID: 1, ResourceActor: 1, AttackPower: 2145})
	b.add(event{SourceID: 10, TargetID: 6, Type: "damage", AbilityGameID: 1, ResourceActor: 2, AttackPower: 337, HitType: 2, Amount: 493})
	b.add(event{SourceID: 10, TargetID: 10, Type: "resourcechange", AbilityGameID: 27788, ResourceChangeType: 3, ResourceChange: 20, Waste: 3})
	b.add(event{SourceID: 10, TargetID: 10, Type: "resourcechange", AbilityGameID: 14157, ResourceChangeType: 4, ResourceChange: 1})
	rows := b.result.Events
	if len(rows) != 4 || rows[0].AttackPower != 2145 || rows[1].AttackPower != 0 || rows[1].Outcome != "Crit" || rows[2].Gain != 17 || rows[2].Amount != 0 || rows[3].GainResource != "CP" {
		t.Fatal(rows)
	}
}

func TestResourceOwner(t *testing.T) {
	b := builder{result: &Import{}, rogues: map[int]bool{10: true}, targets: map[string]bool{}, enemies: map[int]string{6: "Boss"}}
	e := event{SourceID: 10, TargetID: 6, Type: "cast", AbilityGameID: 1, ResourceActor: 1}
	e.ClassResources = append(e.ClassResources, struct{ Type, Amount, Max int }{1, 370, 1000})
	b.add(e)
	e.ResourceActor = 2
	b.add(e)
	b.add(event{SourceID: 12, TargetID: 10, Type: "resourcechange", AbilityGameID: 99, ResourceChangeType: 0, ResourceChange: 80})
	rows := b.result.Events
	if len(rows) != 3 || rows[0].PowerName != "Rage" || rows[0].Power != 37 || rows[1].MaxPower != 0 || rows[2].GainResource != "Mana" {
		t.Fatal(rows)
	}
}
