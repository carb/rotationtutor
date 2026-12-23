# Chillhowl hit and proc audit

[Report 71nHzpNrGLbtMKkw, fight 2, source 10](https://forever.warcraftlogs.com/reports/71nHzpNrGLbtMKkw?fight=2&source=10&type=damage-done&view=timeline) covers 87.133 seconds. The import used the report's gear and talents, Gnome from Eureka!, and Raid estimate. Raid-wide effects and food strength remain estimates. The benchmark uses WoWSims Forever 40c1345b and the Rogue preset. The encounter has one continuously available Beast target.

## Sampling

I ran 5,000 iterations starting at seed 12407, then ran all 5,000 seeds separately and checked each DPS against the original sample. All matched. The comparison below uses aggregate action metrics, resource gains and first-iteration debug logs. The mean was 1,145.66 DPS with SD 51.40. The pull dealt 111,512 damage, or 1,279.79 DPS. Of the simulations, 4,962 fell below it, and 38 exceeded it. This percentile describes the preset with these inputs. Selecting a record pull introduces selection bias.

| Metric | Log | Mean | Mean of 38 higher runs | Timeline example |
|---|---:|---:|---:|---:|
| DPS | 1,279.8 | 1,145.7 | 1,299.8 | 1,292.3 |
| Melee DPS | 263.0 | 201.2 | 221.1 | 223.6 |
| Melee crits | 49 | 35.42 | 41.32 | 41 |
| Melee misses | 7 | 15.99 | 13.45 | 8 |
| Melee dodges | 1 | 6.97 | 5.92 | 11 |
| Melee glances | 41 | 47.60 | 46.45 | 48 |
| Hemorrhage DPS | 245.9 | 185.4 | 212.4 | 235.2 |
| Hemorrhage noncritical hits | 20 | 17.01 | 14.42 | 14 |
| Hemorrhage crits | 10 | 7.99 | 11.42 | 13 |
| Hemorrhage dodges | 1 | 1.60 | 1.26 | 0 |
| Boot Knife CP | 16 | 16.70 | 16.95 | 16 |
| Initiative CP | 3 | 3.98 | 4.00 | 4 |
| Ruthlessness CP | 4 | 7.58 | 8.16 | 10 |
| Darkmantle energy gained | 80 | 44.59 | 75.46 | 129.5 |
| Felstriker seconds | 6.01 | 4.03 | 10.96 | 9.03 |

Only one seed reached 22,912 melee damage. Four reached 21,422 Hemorrhage damage. None matched both. Just 25 had at least 49 melee crits. None had eight or fewer missed plus dodged swings, though the log had 108 attempts versus about 119 simulated. The log has a six-second swing gap between 47.606 and 53.663 seconds. Counts depend on uptime as well as random rolls.

The logged player attempted 31 Hemorrhages versus 26.6 on average. Normal hits averaged 504.7 versus 478.2, and crits averaged 1,132.8 versus 1,004.6. The preset, proc overlap, armor ramp and buffs all affect those comparisons.

## Proc timing

Felstriker was active at 7.889–10.901 and 24.931–27.924 seconds. The first window overlapped Holy Strength, Major Frenzy Potion and Eureka! for three Hemorrhage crits at 8.555, 9.627 and 10.715 seconds (1,322, 1,264 and 1,148 damage). The higher timeline example rolled Felstriker at 22.19, 52.20 and 83.39 seconds. Warcraft Logs merges Holy Strength refreshes while WoWSims can report separate hands.

Darkmantle restored 20 energy at 47.423, 55.890, 59.356 and 72.976 seconds. The log gained 200 energy from eight Shanks and 88 from Thistle Tea. Boot Knife supplied two CP after each Shank. The four Ruthlessness gains all came after 52 seconds. The log gained 30 CP from Hemorrhage versus 21 in the displayed run. The sim trace measures actual before/after deltas including overcap, and the log uses reported gains less waste. Energy totals here exclude passive regeneration.

## Attack power sensitivity

Warcraft Logs reports source AP of 2,145 during a stable post-potion window. WoWSims reports 1,249 melee AP before its target-specific Beast bonus. The reported AP increase during Holy Strength was 22 in the log and 110 in WoWSims. Adding the raw 896 difference would overshoot. I tested flat bonus attack power with the same 5,000 seeds, holding the rotation and other inputs fixed.

| Extra AP | Mean DPS | Runs reaching log | Mean Hemorrhage hit | Mean Hemorrhage crit |
|---|---:|---:|---:|---:|
| 0 | 1,145.7 | 38 | 478.2 | 1,004.6 |
| 210 | 1,225.9 | 795 | 524.3 | 1,101.4 |
| 896 | 1,480.7 | 4,997 | 675.0 | 1,417.8 |

I estimated the 210 AP equivalent from stable Garrote ticks. The sim gained about 6.37 damage per 110 AP. After the potion expired, outside Holy Strength, Garrote ticked for 272–273 in the log versus 260.69 simulated. Adding 210 AP produced 272.86. A separate check on full-stack Deadly Poison IV gave 232–233 logged, 219.39 simulated and 233.10 with the change. With one Holy Strength, the adjusted values were 279.23 and 240.28, also close to the log. This suggests a systematic damage difference. The test cannot identify its source or rule out differences in damage multipliers. No AP adjustment is applied in the app.

## Replay

The 160 runs attempting the logged schedule averaged 1,075.27 DPS with SD 54.83. The original log was 3.73 SD above that mean. The replay rolls fresh outcomes, applies cast deadlines and can miss actions when resources differ. The guard stops before ranking edits. Its threshold is a heuristic and provides no evidence about the existence of a better sequence.
