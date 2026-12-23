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
  const resources = new Set(tracks.flatMap(track => (track.pool ?? []).map(sample => sample.resource)));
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
    diagram.append(lane({casts: replay.casts, events: replay.events, pool: replay.pool}));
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

// A cast snapshot is the value displayed on the cast. The debug log can
// also record the cost and a refund at the same timestamp, after the cast.
function poolBands(track, duration) {
  const samples = new Map();
  const casts = track.casts ?? [];
  for (const sample of [...(track.pool ?? []), ...casts]) {
    if (sample.maxPower > 0 && sample.at >= 0 && sample.at <= duration) samples.set(sample.at, sample);
  }
  const sorted = [...samples.values()].sort((a,b) => a.at - b.at);
  // Prioritize cast values when several readings would print on top of one another.
  const labels = new Set();
  const occupied = new Set();
  for (const sample of [...casts, ...sorted]) {
    if (samples.get(sample.at) !== sample) continue;
    const tick = Math.round(sample.at * 10);
    if (occupied.has(tick)) continue;
    labels.add(sample);
    for (let n = tick - 7; n <= tick + 7; n++) occupied.add(n);
  }
  return sorted.map((sample, i) => {
    // Center readings on the clock. Never bridge long gaps with a stale value.
    const start = Math.max(0, sample.at - .5, ((sorted[i-1]?.at ?? -1) + sample.at) / 2);
    const end = Math.min(duration, sample.at + .5, ((sorted[i+1]?.at ?? duration + 1) + sample.at) / 2);
    return {sample, start, end, label: labels.has(sample)};
  });
}

function resourceGains(track) {
  const casts = track.casts ?? [];
  const events = track.events ?? [];
  // WCL may put the gain a few milliseconds before its cast. Use the
  // source ID, not just the timestamp, to separate procs from direct gains.
  const direct = new Set();
  const builders = new Set();
  const gains = events.filter(e => e.at >= 0 && e.amount > 0 && ["CP","Energy","Rage","Mana"].includes(e.result));
  for (const gain of gains) {
    const cast = casts.find(c => Math.abs(c.at - gain.at) <= .15 && sameAction(c, gain));
    if (!cast) continue;
    direct.add(gain);
    // Only learn a one-point builder when the cap could not have clipped it.
    if (gain.result === "CP" && gain.amount === 1 && cast.maxPoints && (cast.points ?? 0) < cast.maxPoints - 1) {
      builders.add(gain.entity.spellId);
    }
  }
  return gains.filter(gain => !direct.has(gain) ||
    (gain.result === "CP" && gain.amount > 1 && builders.has(gain.entity.spellId)));
}

function comboDots(points, max) {
  const dots = el("span", undefined, "combo-dots");
  dots.setAttribute("role", "img");
  dots.setAttribute("aria-label", `${points} of ${max} combo points`);
  for (let n = 0; n < Math.min(max, 10); n++) dots.append(el("i", undefined, n < points ? "filled" : ""));
  return dots;
}

function timelineLane(track, changes, {duration, interval, peak, y}) {
  const lane = el("div", undefined, changes ? "cast-lane adjusted" : "cast-lane");
  const readings = poolBands(track, duration);
  for (const {sample, start, end, label: showValue} of readings) {
    const band = el("div", undefined, "pool-band");
    const value = sample.power ?? 0;
    band.dataset.resource = sample.resource;
    band.style.top = y(start);
    band.style.height = y(end - start);
    band.style.setProperty("--fill", `${Math.min(100, 100 * value / sample.maxPower)}%`);
    const label = `${time(sample.at)} · ${sample.resource} ${textNumber.format(value)}/${sample.maxPower}`;
    band.title = label;
    band.setAttribute("aria-label", label);
    if (showValue) {
      const number = el("small", textNumber.format(value));
      number.style.top = y(sample.at - start);
      band.append(number);
    }
    lane.append(band);
  }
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
    if (cast.maxPower) {
      node.dataset.pool = cast.resource;
      node.dataset.balance = `${cast.resource} ${cast.power ?? 0}/${cast.maxPower}`;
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
      if (gain.result === "CP") marker.append(comboDots(gain.amount, gain.amount));
      else marker.dataset.resource = gain.result;
      width = gain.amount >= 1000 ? 3 : 2;
    } else {
      if (change) {
        marker.classList.add(change.skip ? "removed" : "changed");
        if (change.old) {
          marker.append(icon(change.old), el("span", "→"));
          width += 2;
        }
      }
      marker.append(icon(cast));
      if (!change?.skip && cast.maxPoints) {
        marker.append(comboDots(cast.points ?? 0, cast.maxPoints));
        width += Math.ceil(cast.maxPoints * 7 / 36);
      }
      if (change?.label) {
        marker.append(el("span", change.label));
        width += Math.ceil((change.label.length * 7 + 5) / 36);
      }
    }
    let slot = gain ? 1 : 0;
    while (ends.slice(slot, slot + width).some(end => end > at)) slot++;
    for (let n = slot; n < slot + width; n++) ends[n] = at + .9;
    marker.style.left = `${slot * 36}px`;
    lane.append(marker);
  }
  lane.dataset.slots = ends.length;
  return lane;
}
