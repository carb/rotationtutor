# WoWSims Forever tooltip coverage

Revision `40c1345bec8195c7db6418c3bfef1a6fa12beafc`. The audit uses the same row counts as the [icon audit](icon-coverage.md). It exercises the Go catalog and the browser renderer with both the sample rogue and the default WoWSims tooltip profile.

| Catalog | Rows | Effect text | Stats or other details only | Name only |
| --- | ---: | ---: | ---: | ---: |
| Database items and consumables | 12,054 | 1,572 | 10,482 | 0 |
| Database spells | 2,663 | 1,617 | 1,046 | 0 |
| Enchant rows | 268 | 257 | 11 | 0 |
| Extended items | 13,247 | 5,581 | 7,666 | 0 |
| Extended spells | 30,512 | 19,001 | 10,537 | 974 |
| **Total** | **58,744** | **28,028** | **29,742** | **974** |

Effect text includes spell descriptions, aura text, and labeled item effects, including learned spells. Other details can be as brief as a rank, cost, duration, or item level. A tooltip can be useful without a description, especially for stat-only equipment. These counts measure the presence of content, not its accuracy or completeness. [Name-only rows](tooltip-gaps.csv) retain the Wowhead link. The audit does not check external pages.

## Formulas

3,696 spell rows contain formula or conditional tokens in description or aura text. Some evaluate to constants. For the sample rogue, 150 spell tooltips change compared with the default profile, including header changes. The audit checks for invalid numeric output, verifies that increasing attack power changes Death Mark, and checks Rupture against the sample's talents.

The [WoWSims tooltip evaluator](https://github.com/wowsims/forever/blob/40c1345bec8195c7db6418c3bfef1a6fa12beafc/ui/sim/proto/tooltips.ts) uses the analyzed build's final character stats, equipped weapons, talent ranks, class, initial form, and damage and healing multipliers. The app computes these once per report using WoWSims ComputeStats with the same raid and encounter settings as the simulation. Modeled buffs and consumables contribute where WoWSims includes them in the character sheet.

These are character-sheet estimates. The sheet excludes transient procs and separate target or area bonuses. The timeline adds observed resources and timestamps without recalculating stats at each cast. Auras with external or unknown sources use the default profile. Imported gear, talents, and buffs can be incomplete. The evaluator can only apply scaling present in the pinned formulas. The analysis engine currently accepts rogues.

## Reproduce

Run `make setup` and then `node scripts/audit-tooltips.mjs` from the repository root using Node 24. The audit regenerates the gap CSV. On WoWSims upgrades, run `node scripts/tooltip-engine.mjs` after setup to regenerate the checked-in evaluator from the pinned TypeScript and protobuf enums, then repeat the audit. Building and running the app requires no Node installation.
