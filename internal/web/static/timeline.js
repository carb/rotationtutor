"use strict";

function timelineView(result) {
  const {sim, raid, replay, interval} = result.timeline;
  const duration = result.encounter.seconds;
  const plans = replay?.alternatives ?? [];
  const scroll = el("div", undefined, "timeline-scroll");
  scroll.tabIndex = 0;
  scroll.setAttribute("aria-label", "Rotation timeline");
  const header = el("div", undefined, "timeline-head");
  const diagram = el("div", undefined, "timeline-diagram");
  const scale = 36;
  const y = seconds => `${seconds * scale}px`;
  diagram.style.height = y(duration);
  diagram.style.setProperty("--second", y(1));
  const axis = el("div", undefined, "time-axis");
  for (let at = 0; at <= duration; at += interval) {
    const tick = el("span", time(at).replace(/\.0$/, ""));
    tick.style.top = y(at);
    axis.append(tick);
  }
  diagram.append(axis);
  const tracks = [sim, raid, ...plans.map(plan => plan.track)];
  const resources = new Set(tracks.flatMap(track => [...(track.casts ?? []), ...resourceGains(track)]
    .filter(sample => sample.maxPower && sample.result !== "CP").map(sample => sample.resource ?? sample.result)));
  const controls = el("div", undefined, "timeline-mode");
  controls.setAttribute("role", "group");
  controls.setAttribute("aria-label", "Timeline background");
  const select = mode => {
    scroll.dataset.mode = mode;
    for (const button of controls.children) button.setAttribute("aria-pressed", button.value === mode);
  };
  if (resources.size) {
    for (const mode of [...resources, "DPS"]) {
      const button = el("button", mode);
      button.type = "button";
      button.value = mode;
      button.addEventListener("click", () => {
        select(mode);
        savePreference("timelineMode", mode);
      });
      controls.append(button);
    }
  }
  const saved = preference("timelineMode", "");
  select(resources.has(saved) || saved === "DPS" ? saved : resources.values().next().value ?? "DPS");
  const peak = Math.max(1, ...tracks
    .flatMap(track => track.damage ?? []));
  const lane = (track, changes) => timelineLane(track, changes, {duration, interval, peak, y});
  const heading = (title, value) => {
    const label = el("div", title);
    label.append(el("small", value));
    return label;
  };
  const dps = value => `${textNumber.format(value)} DPS`;
  const adjusted = el("div", undefined, "plan-heading");
  const samples = result.timeline.values ?? [];
  const selection = samples.some(v => v > raid.dps) ? "example" : "P90 · no higher run";
  header.append(controls, heading("WoWSims", dps(sim.dps) + " · " + selection), heading("Raid log", dps(raid.dps)), adjusted);
  const recorded = lane(raid);
  diagram.append(lane(sim), recorded);
  if (plans.length) {
    const choose = el("select");
    choose.setAttribute("aria-label", "Adjusted rotation");
    plans.forEach((plan, i) => choose.add(new Option(`Plan ${i + 1}   +${dps(plan.gain)}`, i)));
    const summary = el("small", `vs ${dps(replay.dps)} replay · ${replay.iterations} runs`);
    adjusted.append(choose, summary);
    const redraw = () => {
      const plan = plans[choose.selectedIndex];
      const edits = timelineChanges(replay.schedule, plan.schedule);
      const changes = new Map();
      const affected = new Set();
      // Show instructions only for deliberate edits. A later cast may fail
      // in one iteration due to resource variance.
      const executed = new Set(plan.track.casts ?? []);
      for (const [attempt, change] of edits) {
        if (change?.skip) {
          if (!replay.casts.some(c => sameAction(c, attempt) && Math.abs(c.at - attempt.at) < 1)) continue;
          changes.set(attempt, change);
          affected.add(attempt);
          continue;
        }
        const cast = [...executed].find(c => sameAction(c, attempt) &&
          c.at >= attempt.at - 0.001 && c.at < attempt.at + 1);
        if (!cast) continue;
        executed.delete(cast);
        changes.set(cast, change);
        if (change?.source) affected.add(change.source);
      }
      for (const cast of executed) changes.set(cast, null);
      recorded.querySelectorAll(".cast-marker:not(.resource-gain)").forEach((marker, index) => {
        marker.classList.toggle("affected", affected.has(replay.schedule[index]));
      });
      const next = lane(plan.track, changes);
      diagram.querySelector(".adjusted")?.remove();
      diagram.append(next);
    };
    choose.addEventListener("change", redraw);
    redraw();
  } else if (replay?.mismatch) {
    adjusted.append(heading("Replay outside ±3 SD", `${dps(replay.dps)} · plans paused`));
    diagram.append(lane({casts: replay.casts, events: replay.events}));
  } else {
    adjusted.append(heading("Adjusted", replay ? "No clear gain" : "Replay unavailable"));
  }
  const fit = () => {
    const lanes = diagram.querySelectorAll(".cast-lane");
    const widths = [146, 146, 190].map((min, index) =>
      Math.max(min, Number(lanes[index]?.dataset.slots ?? 0) * 36 + 52));
    scroll.style.setProperty("--timeline-width", `${88 + widths.reduce((sum, width) => sum + width)}px`);
    scroll.style.setProperty("--lane-columns", widths.map(width => `minmax(${width}px, 1fr)`).join(" "));
  };
  header.addEventListener("change", fit);
  fit();
  scroll.append(header, diagram);
  const view = el("div");
  if (samples.length) view.append(distribution(result.timeline));
  if (raid.events?.length && sim.events?.length) view.append(eventComparison(sim, raid));
  view.append(scroll);
  return view;
}

function sameAction(a, b) {
  return a.entity.spellId === b.entity.spellId && a.entity.itemId === b.entity.itemId;
}

// Match unchanged casts first, then nearby shifts, then substitutions.

function timelineChanges(before, after) {
  const remaining = new Set(before);
  const changes = new Map();

  for (const [limit, replace] of [[0.15, false], [4, false], [0.3, true]]) {
    for (const cast of after) {
      if (changes.has(cast)) continue;
      let nearest;
      let distance = limit;
      for (const old of remaining) {
        const delta = Math.abs(cast.at - old.at);
        if (delta <= distance && (replace || sameAction(old, cast))) {
          nearest = old;
          distance = delta;
        }
      }
      if (!nearest) continue;
      remaining.delete(nearest);
      const offset = cast.at - nearest.at;
      const shift = offset < 0 ? "earlier" : "later";
      changes.set(cast, replace ? {old: nearest, source: nearest} :
        distance <= 0.15 ? null : {source: nearest, label: `${Math.abs(offset).toFixed(1)}s ${shift}`});
    }
  }
  for (const cast of after) if (!changes.has(cast)) changes.set(cast, {label: "Add"});
  for (const cast of remaining) changes.set(cast, {label: "Skip", skip: true});
  return changes;
}

function resourceGains(track) {
  return (track.events ?? []).filter(event => event.bonus);
}

function comboDots(points, max, added = 0) {
  const dots = el("span", undefined, "combo-dots");
  const label = added ? `+${added} CP · ${points}/${max}` : `Spent ${points} CP`;
  dots.setAttribute("role", "img");
  dots.setAttribute("aria-label", label);
  dots.title = label;
  for (let n = 0; n < Math.min(max, 10); n++) {
    dots.append(el("i", undefined, n >= points ? "" : n >= points - added ? "new" : "filled"));
  }
  return dots;
}

// Keep the scale and size identical for every reading, even when several
// actions share a timestamp. Only the filled fraction changes.
function castResources(sample) {
  const box = el("span", undefined, "cast-resources");
  const resource = sample.resource ?? sample.result;
  if (resource !== "CP" && sample.maxPower) {
    const value = sample.power ?? 0;
    const band = el("span", textNumber.format(value), "pool-band");
    band.dataset.resource = resource;
    band.style.setProperty("--fill", `${Math.min(100, 100 * value / sample.maxPower)}%`);
    band.title = `${resource} ${textNumber.format(value)}/${sample.maxPower}`;
    band.setAttribute("aria-label", band.title);
    box.append(band);
  }
  if (sample.spent || sample.added) {
    box.append(comboDots(sample.spent || sample.points, sample.maxPoints, sample.added));
  }
  return box;
}

function timelineLane(track, changes, {duration, interval, peak, y}) {
  const lane = el("div", undefined, changes ? "cast-lane adjusted" : "cast-lane");
  (track.damage ?? []).forEach((amount, index) => {
    const seconds = Math.min(interval, duration - index * interval);
    if (seconds <= 0) return;
    const band = el("div", undefined, "damage-band");
    band.style.top = y(index * interval);
    band.style.height = y(seconds);
    band.style.setProperty("--fill", `${100 * amount / peak}%`);
    if (seconds >= 1) band.append(el("small", textNumber.format(amount / seconds)));
    lane.append(band);
  });
  const casts = changes ? [...changes.keys()].sort((a,b) => a.at - b.at) : track.casts ?? [];
  const ends = [];
  const icon = cast => {
    const node = entity(cast.name, cast.entity, true);
    node.dataset.castTime = time(cast.at);
    if (cast.maxPower && cast.result !== "CP") {
      node.dataset.pool = cast.resource ?? cast.result;
      node.dataset.balance = `${node.dataset.pool} ${textNumber.format(cast.power ?? 0)}/${cast.maxPower}`;
    }
    node.setAttribute("aria-label", `${cast.name} · ${time(cast.at)}`);
    return node;
  };
  // Casts and triggered gains share the same collision layout and time scale.
  const entries = [...casts.map(cast => ({cast, at: cast.at})),
    ...resourceGains(track).map(gain => ({gain, at: gain.at}))].sort((a,b) => a.at - b.at);
  for (const {cast, gain, at} of entries) {
    const change = changes?.get(cast);
    const marker = el("div", undefined, "cast-marker");
    marker.style.top = y(at);
    let width = 1;
    if (gain) {
      marker.classList.add("resource-gain");
      const source = icon(gain);
      const amount = "+" + textNumber.format(gain.amount);
      source.dataset.context = `${amount} ${gain.result}`;
      source.setAttribute("aria-label", `${gain.name} · ${source.dataset.context} · ${time(at)}`);
      marker.append(source, el("b", gain.result === "CP" ? "+" : amount));
      if (gain.result === "CP") {
        marker.append(comboDots(gain.amount, gain.amount, gain.amount));
        width = 2;
      } else {
        marker.dataset.resource = gain.result;
        marker.append(castResources(gain));
        width = (gain.amount >= 1000 ? 3 : 2) + (gain.maxPower ? 2 : 0);
      }
    } else {
      if (change) {
        marker.classList.add(change.skip ? "removed" : "changed");
        if (change.old) {
          marker.append(icon(change.old), el("span", "→"));
          width += 2;
        }
      }
      marker.append(icon(cast));
      if (!change?.skip && (cast.maxPower || cast.spent || cast.added)) {
        marker.append(castResources(cast));
        width += 2;
      }
      if (change?.label) {
        marker.append(el("span", change.label));
        width += Math.ceil((change.label.length * 7 + 5) / 36);
      }
    }
    let slot = gain?.result === "CP" ? 1 : 0;
    while (ends.slice(slot, slot + width).some(end => end > at)) slot++;
    for (let n = slot; n < slot + width; n++) ends[n] = at + .9;
    marker.style.left = `${slot * 36}px`;
    lane.append(marker);
  }
  lane.dataset.slots = ends.length;
  return lane;
}
