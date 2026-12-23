import {readFileSync} from "node:fs";
import {runInNewContext} from "node:vm";
import test from "node:test";
import assert from "node:assert/strict";

const source = readFileSync(new URL("../internal/web/static/timeline.js", import.meta.url), "utf8");
function el(tag, text, cls) {
  return {
    tag, text, cls, dataset: {}, children: [],
    style: {setProperty(key, value) { this[key] = value; }},
    append(...children) { this.children.push(...children); },
    setAttribute(key, value) { this[key] = value; },
  };
}
const {castResources, resourceGains} = runInNewContext(source + "\n({castResources, resourceGains})",
  {el, textNumber: new Intl.NumberFormat("en")});

test("one bar per observed balance and no bar for missing data or CP procs", () => {
  const energy = {resource: "Energy", maxPower: 105};
  const [empty] = castResources(energy).children;
  assert.equal(empty.style["--fill"], "0%");
  const [full] = castResources({...energy, power: 105}).children;
  assert.equal(full.style["--fill"], "100%");
  assert.equal(castResources({}).children.length, 0);
  assert.equal(castResources({result: "CP", power: 3, maxPower: 5}).children.length, 0);
  const proc = {result: "Energy", bonus: true, amount: 20, power: 60, maxPower: 100};
  const [bonus] = resourceGains({events: [proc, {result: "CP", amount: 2}]});
  assert.equal(castResources(bonus).children[0].style["--fill"], "60%");
});

test("builders highlight only new points and finishers show the full spend", () => {
  const dots = cast => castResources({maxPoints: 5, ...cast}).children[0];
  const builder = dots({points: 4, added: 2});
  assert.deepEqual(builder.children.map(n => n.cls), ["filled", "filled", "new", "new", ""]);
  assert.equal(builder.title, "+2 CP · 4/5");
  const finisher = dots({points: 1, spent: 5});
  assert.equal(finisher.title, "Spent 5 CP");
  assert.equal(finisher.children.filter(n => n.cls === "filled").length, 5);
  assert.equal(castResources({points: 4, maxPoints: 5}).children.length, 0);
});
