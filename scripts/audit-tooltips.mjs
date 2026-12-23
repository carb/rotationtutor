#!/usr/bin/env node
import {execFileSync} from "node:child_process";
import {readFileSync, writeFileSync} from "node:fs";
import {runInNewContext} from "node:vm";
import assert from "node:assert/strict";

const ui = ["wowsims", "tooltips"].map(name => readFileSync("internal/web/static/"+name+".js","utf8")).join("\n");
const {tooltipProfile,tooltipLines} = runInNewContext(ui+"\n({tooltipProfile,tooltipLines})");
const [profile,...rows] = execFileSync("go", ["run","-tags=with_db","scripts/tooltip-audit.go"], {encoding:"utf8",maxBuffer:128*1024*1024}).trim().split("\n").map(line=>JSON.parse(line));
const player = tooltipProfile(profile);
assert(player.value("AP") > 0 && player.value("MWB") > 0);
assert.equal(player.talentPoints(14138),5);
assert.equal(player.procParent(14157),14156);
assert.equal(tooltipProfile().procParent(14157),14157);
const ruthlessness = rows.find(([group,id])=>group==="Spells" && id===14156)[2];
for (const rank of [1,2,3]) {
  const p = tooltipProfile({...profile,talents:{14156:rank}});
  const lines = tooltipLines(ruthlessness,p,p.procParent(14157));
  assert(lines.some(line=>line.text===`Rank ${rank}/3`));
  assert(lines.some(line=>line.text.includes(`${rank*20}%`)));
}
const groups = {};
let formulaCount = 0;
const plain = tooltipProfile();
const boosted = tooltipProfile({...profile, stats:profile.stats.map((x,i)=>i===14 ? x+100 : x)});
const gaps = [];
for (const [group,id,tip] of rows) {
  const totals = groups[group] ??= {total:0, effect:0, metadata:0, nameOnly:0, missing:0, dynamic:0};
  totals.total++;
  const render = (p,aura=false) => tooltipLines(tip,p,id,aura);
  const lines = render(player);
  const base = render(plain);
  if (tip.spell && group !== "Enchant sources" && [tip.spell.d,tip.spell.a].some(tokens=>tokens?.some(t=>typeof t==="object"))) formulaCount++;
  if (id===1325758 && group==="Spells") assert.notDeepEqual(lines,render(boosted));
  const all = [...lines,...base,...render(player,true),...render(plain,true)];
  for (const line of all) assert(!/\b(NaN|Infinity|undefined)\b|\[object Object\]/.test(line.text+" "+(line.right ?? "")),group+" "+id);
  const effect = lines.some(l=>["effect","description"].includes(l.style));
  if (JSON.stringify(lines)!==JSON.stringify(base)) totals.dynamic++;
  const category = !tip.name ? "missing" : effect ? "effect" : lines.length ? "metadata" : "nameOnly";
  totals[category]++;
  if (category==="missing"||category==="nameOnly") gaps.push([group,id,tip.name,category]);
  if (group==="Spells" && id===11275) {
    assert.notDeepEqual(lines,base);
    assert(!lines.some(line => line.text.endsWith("base duration")));
    assert.match(lines.find(line => line.style === "description").text, /over 22 secs/);
  }
}
assert.equal(rows.length, 58744);
for (const [name, group] of Object.entries(groups)) {
  assert.equal(group.missing, 0, name);
  if (name !== "Extra spells") assert.equal(group.nameOnly, 0, name);
}
console.log("Spell descriptions or auras with formula tokens:",formulaCount);
console.table(groups);
const csv = gaps.sort().map(row=>row.map(value=>'"'+String(value).replaceAll('"','""')+'"').join(","));
writeFileSync("docs/tooltip-gaps.csv",["group,id,name,category",...csv,""].join("\n"));
