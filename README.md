# RotationTutor

RotationTutor compares a WoW Forever Rogue raid pull with a local WoWSims simulation. It reads Advanced Combat Logs and WoWSims Exporter JSON.

## Run locally

Install Go 1.27.5, Git, Make, and `protoc`. The setup script fetches the pinned WoWSims revision and generates its Go protobuf types.

```sh
make setup
make test
make run
```

Open [RotationTutor](http://127.0.0.1:8765/). Upload a plain or gzip-compressed combat log, select the encounter and character, and paste or load the addon's JSON. Select a review focus and click **Analyze pull**. Use [pull.txt](testdata/pull.txt) and [rogue.json](testdata/rogue.json) to analyze a synthetic 150-second Rogue pull. The fixture replays the preset with seed 12409, Battle Shout and Sunder Armor. It omits Blood Fury, delays Death Mark from 0:22 into Rupture’s 0:26 slot, and drops Garrote at 0:55.2. WoWSims resolved the resulting casts, damage and aura changes. The log includes energy snapshots at cast time. The smaller sparse.txt fixture exercises parser and survival edge cases.

To run a compiled copy, use `make build` and `./bin/rotationtutor`. Pass `-port 8766` to change the port. The app binds to loopback. It serves bundled icons locally and loads additional artwork from WoWSims or Wowhead. Combat logs, character exports, and simulation results stay on this computer.

## Warcraft Logs

Create a confidential [Warcraft Logs API client](https://www.warcraftlogs.com/api/clients/) for public reports. Leave PKCE off. If required, enter `http://127.0.0.1:8765/` as the redirect URL. The server uses the client credentials grant.

Save this JSON at `~/.config/rotationtutor/wcl.json` with owner-only permissions (`chmod 600`), or set `WCL_CLIENT_ID` and `WCL_CLIENT_SECRET` before starting the server.

```json
{"client_id":"YOUR_CLIENT_ID","client_secret":"YOUR_CLIENT_SECRET"}
```

Paste a Forever report URL with a numbered fight into **Warcraft Logs fight URL** and click **Import**. The server requests that fight and its events from Warcraft Logs. A Rogue selected in the link is preselected. Check the imported gear and talents, select the race, and click **Analyze pull**. For missing or incompatible builds, load a matching WoWSims JSON export. The server reads credentials on each import and retains the last four imports in memory for reanalysis. Private reports require separate user authorization and are unsupported.

## Benchmark settings

For boss stats, consumables, or a custom rotation, load the full **Export → JSON** output from the WoWSims Forever Rogue simulator under **Sim options**. If you also provide the addon export, it supplies current gear and talents. Set the benchmark to **Observed** for supported raid auras logged for at least 90% of the pull, or **WoWSims JSON** for the buffs in your full export.

The benchmark uses one continuously available target and the recorded pull duration. Movement, target swaps, deaths, and incomplete aura history affect the comparison. DPS impact estimates use one simulation per disabled ability and can overlap.

## Add a review focus

Implement `tutor.Analyzer` and register its constructor in the Fx `tutors` group in [main.go](cmd/rotationtutor/main.go). The analyzer receives parsed pull evidence, benchmark metrics, and ability comparisons through `tutor.Review`. The server lists registered profiles in the browser. [coaches.go](internal/coaches/coaches.go) contains the built-in profiles.

See the [icon coverage audit](docs/icon-coverage.md) for verified artwork and remaining fallbacks.

The engine links directly to [WoWSims Forever](https://github.com/wowsims/forever). The bundled Rogue APL comes from that revision under the [WoWSims MIT license](internal/forever/LICENSE-WoWSims). World of Warcraft icons are Blizzard artwork. See the audit for the artwork sources.
