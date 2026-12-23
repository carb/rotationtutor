import {readFileSync} from "node:fs";
import {runInNewContext} from "node:vm";
import test from "node:test";
import assert from "node:assert/strict";

const source = readFileSync(new URL("../internal/web/static/timeline.js", import.meta.url), "utf8");
const {poolBands, resourceGains} = runInNewContext(source + "\n({poolBands, resourceGains})");

test("pool prioritizes cast readings, preserves zero and leaves gaps blank", () => {
  const sample = (at, power) => ({at, power, maxPower: 105, resource: "Energy"});
  const bands = poolBands({pool: [sample(0, 40), sample(1, 0), sample(6, 50)], casts: [sample(0, 70)]}, 6);
  assert.equal(bands.length, 3);
  assert.equal(bands[0].sample.power, 70);
  assert.equal(bands[1].sample.power, 0);
  assert.equal(bands[1].end, 1.5);
  assert.equal(bands[2].start, 5.5);
  assert.equal(bands[2].end, 6);
});

test("only effective procs and unexpected multi-point gains get markers", () => {
  const cast = (at, spellId, points = 0) => ({at, entity: {spellId}, points, maxPoints: 5});
  const gain = (at, spellId, amount, result = "CP") => ({at, entity: {spellId}, amount, result});
  const tea = {at: 6, entity: {itemId: 7676}};
  const casts = [cast(0, 14183), cast(1, 16511), cast(2, 16511), cast(3, 1325758, 5), tea];
  const events = [
    gain(0, 14183, 2), gain(.998, 16511, 1), gain(2, 16511, 2),
    gain(3.01, 14157, 1), gain(4, 27788, 0, "Energy"), gain(5, 27788, 17, "Energy"),
    {...tea, result: "Energy", amount: 85}, gain(7, 99, 10, "Rage"), gain(8, 100, 100, "Mana"),
  ];
  assert.deepEqual(Array.from(resourceGains({casts, events}), e => e.at), [2, 3.01, 5, 7, 8]);
});
