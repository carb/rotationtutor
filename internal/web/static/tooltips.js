"use strict";

// The catalog is shared across reports. Only the rendered text is player-specific.
function tooltipProfile(sheet) {
  const talents = new Map(Object.entries(sheet?.talents ?? {}).map(([id, rank]) => [Number(id), rank]));
  const player = wowTooltips.tooltipPlayer(
    {getStat: id => sheet?.stats?.[id]},
    {getEquippedItem: slot => ({item: sheet?.weapons?.[slot]})},
    talents, {...sheet, done: sheet?.damage ? sheet : undefined});
  player.procParent = id => sheet?.procParents?.[id] ?? id;
  return player;
}

function tooltipLines(data, player, id, aura = false) {
  const lines = [];
  const add = (style, text, right) => {
    if (text || right) lines.push({style, text, right});
  };
  const render = segments => wowTooltips.renderTooltipText(segments ?? [], player);
  const description = (spell, rank) => render(spell.x?.[rank - 1] ?? spell.d) || render(spell.a);
  const spell = data.spell;
  if (spell) {
    const rank = player.talentPoints(id);
    add("rank", spell.x && rank ? `Rank ${rank}/${spell.x.length}` : spell.r);
    if (!aura) {
      for (const [left, right] of wowTooltips.renderTooltipHeader(spell.h ?? [], player)) {
        add("header", left, right);
      }
    }
    add("description", (aura && render(spell.a)) || description(spell, rank));
  }
  // A finisher's raw duration can be shorter than every playable rank.
  const timed = lines.some(line => line.style === "description" && /\d\s*(?:secs?|seconds?|mins?|minutes?|hours?)\b/i.test(line.text));
  for (const detail of data.details ?? []) {
    if (timed && detail.endsWith("base duration")) continue;
    add(detail.startsWith("Item level") || detail.endsWith("base duration") ? "rank" : "stat", detail);
  }
  for (const effect of data.effects ?? []) {
    const label = {0:"Use", 1:"Equip", 2:"Chance on hit", 6:"Teaches"}[effect.trigger];
    const text = effect.trigger === 6 ? effect.spell.n : description(effect.spell) || effect.spell.n;
    const cooldown = effect.cooldown / 1000;
    const duration = cooldown % 60 ? `${cooldown} sec` : `${cooldown / 60} min`;
    add("effect", `${label}: ${text}${cooldown > 0 ? " (" + duration + " cooldown)" : ""}`);
  }
  add("flavor", data.flavor);
  return lines;
}
