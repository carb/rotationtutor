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
  const peak = Math.max(1, ...[sim, raid, ...plans.map(plan => plan.track)]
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
  header.append(el("div"), heading("WoWSims", dps(sim.dps) + " · " + selection), heading("Raid log", dps(raid.dps)), adjusted);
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
      recorded.querySelectorAll(".cast-marker").forEach((marker, index) => {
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
    diagram.append(lane({...raid, casts: replay.casts, damage: []}));
  } else {
    adjusted.append(heading("Adjusted", replay ? "No clear gain" : "Replay unavailable"));
  }
  const fit = () => {
    const lanes = diagram.querySelectorAll(".cast-lane");
    const widths = [146, 146, 190].map((min, index) =>
      Math.max(min, Number(lanes[index]?.dataset.slots ?? 0) * 36 + 12));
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
    const resources = [];
    if (cast.maxPower) resources.push(`${cast.resource} ${cast.power ?? 0}/${cast.maxPower}`);
    if (cast.maxPoints) resources.push(`${cast.points ?? 0}/${cast.maxPoints} CP`);
    node.dataset.resources = resources.join(" · ");
    node.setAttribute("aria-label", `${cast.name} · ${time(cast.at)}`);
    return node;
  };
  for (const cast of casts) {
    const change = changes?.get(cast);
    const marker = el("div", undefined, "cast-marker");
    marker.style.top = y(cast.at);
    // Reserve horizontal slots only while icons intersect on the time axis.
    let slot = 0;
    const showPower = !change?.skip && (cast.maxPower || cast.maxPoints);
    const width = (change?.old ? 2 : 1) + (showPower ? 1 : 0) +
      Math.ceil((change?.label?.length ?? 0) * 7 / 36);
    while (ends.slice(slot, slot + width).some(end => end > cast.at)) slot++;
    for (let n = slot; n < slot + width; n++) ends[n] = cast.at + 0.9;
    marker.style.left = `${slot * 36}px`;
    if (change) {
      marker.classList.add(change.skip ? "removed" : "changed");
      if (change.old) marker.append(icon(change.old), el("span", "→"));
    }
    marker.append(icon(cast));
    if (showPower) {
      const stats = el("span", undefined, "cast-power");
      if (cast.maxPower) stats.append(el("small", `${cast.power ?? 0} ${cast.resource[0]}`));
      if (cast.maxPoints) stats.append(el("small", `${cast.points ?? 0} CP`));
      marker.append(stats);
    }
    if (change?.label) marker.append(el("span", change.label));
    lane.append(marker);
  }
  lane.dataset.slots = ends.length;
  return lane;
}
