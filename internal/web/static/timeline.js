"use strict";

function timelineView(result) {
  const timeline = result.timeline;
  const interval = timeline.interval;
  const duration = result.encounter.seconds;
  const bucketCount = Math.ceil(duration / interval);
  const bucketFor = (at) => Math.min(Math.floor(at / interval), bucketCount - 1);
  const views = [timeline.sim, timeline.raid].map((track) => {
    const casts = Array.from({length: bucketCount}, () => []);
    for (const cast of track.casts ?? []) casts[bucketFor(cast.at)].push(cast);
    return {...track, casts};
  });
  const findings = result.practice.find((view) => view.profile.id === "dps")?.findings ?? [];
  const marks = Array.from({length: bucketCount}, () => []);
  const pullFindings = [];
  for (const finding of findings) {
    const buckets = new Set((finding.issueAt ?? []).map(bucketFor));
    if (buckets.size) {
      for (const bucket of buckets) marks[bucket].push(finding);
    } else {
      pullFindings.push(finding);
    }
  }

  const scroll = el("div", undefined, "timeline-scroll");
  scroll.tabIndex = 0;
  scroll.setAttribute("aria-label", "Rotation timeline");
  const table = el("table", undefined, "timeline");
  const columns = ["Time", "WoWSims · 1 iteration", "Raid log", "Deviations"];
  const header = table.createTHead().insertRow();
  for (const [index, label] of columns.entries()) {
    const cell = el("th", index === 0 ? "" : label);
    cell.scope = "col";
    if (index === 0) cell.setAttribute("aria-label", label);
    if (index === 1 || index === 2) {
      cell.append(el("small", `${textNumber.format(views[index - 1].dps)} target DPS`, "muted"));
    }
    if (index === 3 && pullFindings.length) {
      const overview = el("details", undefined, "timeline-overview");
      overview.append(el("summary", `Whole pull (${pullFindings.length})`), ...pullFindings.map((finding) => timelineNote(finding)));
      cell.append(overview);
    }
    header.append(cell);
  }
  const body = table.createTBody();
  for (let index = 0; index < bucketCount; index++) {
    const row = body.insertRow();
    const from = index * interval;
    const seconds = Math.min(interval, duration - from);
    const axis = el("th", index % 2 === 0 ? time(from).replace(/\.0$/, "") : "");
    axis.scope = "row";
    if (index % 2 !== 0) axis.setAttribute("aria-label", time(from));
    row.append(axis);
    for (const [lane, track] of views.entries()) {
      const cell = row.insertCell();
      cell.append(timelineLane(track.casts[index], track.damage?.[index], seconds, lane === 1 && marks[index].length > 0));
    }
    const notes = row.insertCell();
    for (const finding of marks[index]) {
      const times = finding.issueAt.filter((at) => bucketFor(at) === index);
      notes.append(timelineNote(finding, times));
    }
  }
  scroll.append(table);
  return scroll;
}

function timelineLane(casts, damage, seconds, flagged) {
  const lane = el("div", undefined, flagged ? "timeline-lane flagged" : "timeline-lane");
  if (damage !== undefined) lane.append(el("small", `${textNumber.format(damage / seconds)} DPS`, "timeline-rate"));
  for (const cast of casts) {
    const row = el("div", undefined, "timeline-cast");
    const name = cast.name || (cast.entity.itemId ? `Item ${cast.entity.itemId}` : `Spell ${cast.entity.spellId}`);
    row.append(el("time", time(cast.at)), entity(name, cast.entity));
    lane.append(row);
  }
  return lane;
}

function timelineNote(finding, times) {
  const note = el("div", undefined, "timeline-note");
  note.append(el("strong", finding.focus || finding.title));
  if (finding.focus) note.append(el("span", finding.title, "muted"));
  if (times?.length) {
    note.append(el("small", [...new Set(times.map(time))].join(", "), "timeline-note-label"));
  }
  if (finding.metrics?.length) note.append(measurements(finding.metrics));
  if (finding.dps) note.append(el("span", `~${textNumber.format(finding.dps)} DPS`, "estimate"));
  return note;
}
