# RotationTutor

RotationTutor compares a WoW Forever Rogue raid pull with a local WoWSims simulation. It reads Advanced Combat Logs and WoWSims Exporter JSON.

## Run locally

Install Go 1.27.5, Git, Make, and `protoc`. The JavaScript tests in `make test` also require Node.js 20 or newer. The setup script fetches the pinned WoWSims revision and generates its Go protobuf types and local tooltip descriptions.

```sh
make setup
make test
make run
```

Open [RotationTutor](http://127.0.0.1:8765/). Upload a plain or gzip-compressed combat log, select the encounter and character, and paste or load the addon's JSON. Click **Analyze pull**, then select a focus in **Practice**. Use [pull.txt](testdata/pull.txt) and [rogue.json](testdata/rogue.json) to analyze a synthetic 150-second Rogue pull. The fixture replays the preset with seed 12409, Battle Shout and Sunder Armor. It omits Blood Fury, delays Death Mark from 0:22 into Rupture’s 0:26 slot, and drops Garrote at 0:55.2. WoWSims resolved the resulting casts, damage and aura changes. The log includes energy snapshots at cast time. The smaller sparse.txt fixture exercises parser and survival edge cases.

To run a compiled copy, use `make build` and `./bin/rotationtutor`. Pass `-port 8766` to change the port. The app binds to loopback. It serves bundled icons locally and loads additional artwork from WoWSims or Wowhead. Hover or focus an icon for local details. Links open the corresponding Forever item or spell on Wowhead in a new tab. Combat logs, character exports, and simulation results stay on this computer.

## Comparing game versions

Expand the log date or warning in the report header to inspect the encounter date, client patch if available, WoWSims commit, data build and hotfix. Raw logs can include `BUILD_VERSION` per log segment. Dates without a year remain unknown. For Warcraft Logs, the importer adds the fight offset to the report start time and displays the UTC date. The API’s game edition and parser version cannot identify a client patch.

RotationTutor warns before analysis and in the report. Changes to either of the first two version components get the strongest warning. A different third component gets an advisory. The fourth component alone is ignored. A gap of at least 14 days in either direction also gets an advisory, even when the recorded patch matches. This threshold is a heuristic. The comparison uses the pinned commit date, so an old report and an equally old simulation do not drift apart as time passes.

`make setup` regenerates the snapshot metadata from the pinned revision and the build and hotfix stamps in WoWSims’ spell store inputs. Different data groups are listed separately when their stamps differ. A matching version cannot rule out individual item or ability hotfixes. All simulations use the pinned data, including for flagged encounters.

## Warcraft Logs

Create a confidential [Warcraft Logs API client](https://www.warcraftlogs.com/api/clients/) for public reports. Leave PKCE off. If required, enter `http://127.0.0.1:8765/` as the redirect URL. The server uses the client credentials grant.

Save this JSON at `~/.config/rotationtutor/wcl.json` with owner-only permissions (`chmod 600`), or set `WCL_CLIENT_ID` and `WCL_CLIENT_SECRET` before starting the server.

```json
{"client_id":"YOUR_CLIENT_ID","client_secret":"YOUR_CLIENT_SECRET"}
```

Paste a Forever report URL with a numbered fight into **Warcraft Logs fight URL** and click **Import**. The server requests that fight and its events from Warcraft Logs. A Rogue selected in the link is preselected. Check the imported gear, talents and race (prefilled for recognized racial casts), and click **Analyze pull**. For missing or incompatible builds, load a matching WoWSims JSON export. The server reads credentials on each import and retains the last four imports in memory for reanalysis. Private reports require separate user authorization and are unsupported.

## Benchmark settings

For boss stats, consumables, or a custom rotation, load the full **Export → JSON** output from the WoWSims Forever Rogue simulator under **Sim options**. If you also provide the addon export, it supplies current gear and talents. Select a buff source under **Sim options**.

- **Observed** uses sustained aura evidence (90% coverage, 80% for Gift of Arthas), casts and damage procs. Windfury and Chili damage enable their effects for the simulation. Poison ranks come from damage. Hand assignment uses poison applications near hand-specific hits, with Deadly on the main hand as the fallback for an ambiguous Deadly and Instant pair. Explicit hand selections take priority.
- **Raid estimate** is the Warcraft Logs default. It adds plausible buffs when both the provider class appears in the fight and the ability appears in report-wide metadata. This cannot establish which player received a buff or its uptime. The shared attack power food aura is treated as 40 AP. **Auras** lists inferred inputs separately from measured uptime. Gear procs roll independently in WoWSims.
- **WoWSims JSON** keeps the full export's buff configuration. Set the encounter in that export for custom boss stats. The default encounter treats Chillhowl, Khalith and Broodweaver Arrax as Beasts and Umbrinoth as a Demon.

**Auras → Pre-pull** shows seconds relative to pull. A time marked ≈ assumes natural expiration. **Observed** uses recorded gains and refreshes. **Raid estimate** also works backward from removals with a known duration, excluding deaths. Warcraft Logs imports read surrounding buffs and deaths for each eligible player. Uploaded logs use the selected player’s buffered history and the encounter itself. The [cross-fight audit](docs/chillhowl.md) covers the evidence and remaining discrepancy.

Both import paths use the same duration resolver. The pinned WoWSims spell store supplies durations, its buff manifest supplies raid, party and individual settings, and the consumables database links items to their spell effects. **Timed** means a potion or conjured item was scheduled before pull, or a stat effect was scheduled to end during combat. Encounter procs still roll independently. An empty sim input means the aura was recorded without a corresponding simulation setting.

**Timeline** plots the sampled DPS distribution. The marker percentile is the fraction strictly below the log. The example uses a median run when that beats the log, otherwise the lower median of runs above the log. If none are higher it shows P90. The optimizer keeps its separate near-mean reference.

The timeline defaults to the recorded resource pool. Switch to **DPS** for five-second damage rates. Each cast or independent resource gain with a recorded balance gets a fixed-size bar scaled to its cap. Builders show the resulting combo points, with new points in light red. Finishers show the points spent in red. WoWSims reports actual spending. Raid logs use finisher snapshots when available and otherwise carry forward recorded gains on the target. Missing events can make reconstructed counts incomplete. Guaranteed talent gains are folded into the builder. Small icons identify known random combo-point procs and independent energy, mana or rage gains.

For Warcraft Logs pulls, **Hits & procs** compares the displayed example and the original pull by timestamp. Sim MAP is WoWSims melee attack power before target-specific bonuses. Log AP is the source snapshot when available. The two fields can differ substantially. See the [Chillhowl audit](docs/chillhowl.md) for hit counts, resource procs and AP sensitivity.

The benchmark counts runs reaching the logged DPS. The replay separately attempts logged casts with fresh random rolls. Warcraft Logs plans and estimated practice gains pause when logged DPS is more than three replay standard deviations from the replay mean. This is a diagnostic threshold. Passing it cannot establish that all inputs match.

The benchmark uses one continuously available target and the recorded pull duration. Movement, target swaps, deaths, and incomplete aura history affect the comparison. DPS impact estimates use one simulation per disabled ability and can overlap.

## Add a review focus

Implement `tutor.Analyzer` and register its constructor in the Fx `tutors` group in [main.go](cmd/rotationtutor/main.go). The analyzer receives parsed pull evidence, benchmark metrics, and ability comparisons through `tutor.Review`. The server lists registered profiles in the browser. [coaches.go](internal/coaches/coaches.go) contains the built-in profiles.

See the [icon coverage audit](docs/icon-coverage.md) and [tooltip coverage audit](docs/tooltip-coverage.md) for verified assets, character-specific formulas, and remaining gaps.

## License

RotationTutor is available under the [MIT License](LICENSE).

The engine links directly to [WoWSims Forever](https://github.com/wowsims/forever). The bundled Rogue APL and tooltip evaluator come from that revision under the [WoWSims MIT license](internal/forever/LICENSE-WoWSims). World of Warcraft icons are Blizzard artwork. See the audit for the artwork sources.
