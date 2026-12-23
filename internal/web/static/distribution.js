"use strict";

function distribution({values, raid}) {
  const chart = el("div", undefined, "distribution");
  const scores = values.slice().sort((a, b) => a - b);
  const n = scores.length;
  const low = scores[0], high = scores[n - 1];
  const rank = scores.filter(d => d < raid.dps).length / n;
  const title = el("div", undefined, "distribution-labels");
  const label = `Raid log · P${(100 * rank).toFixed(2)}`;
  title.append(el("strong", label), el("span", `${wholeNumber.format(n)} runs`));
  const plot = el("div", undefined, "histogram");
  plot.setAttribute("role", "img");
  plot.setAttribute("aria-label", `${label}, ${textNumber.format(raid.dps)} DPS. ${n} simulations from ${textNumber.format(low)} to ${textNumber.format(high)} DPS.`);
  // Keep the sampled distribution readable even for a log far outside it.
  const width = Math.max(high - low, 1);
  const left = low - width * .025;
  const right = left + width * 1.05;
  const position = d => Math.max(0, Math.min(1, (d - left) / (right - left)));
  const bins = Array(Math.min(60, Math.ceil(Math.sqrt(n)))).fill(0);
  scores.forEach(d => bins[Math.floor(position(d) * bins.length)]++);
  const peak = Math.max(...bins);
  const edge = i => textNumber.format(left + i * (right - left) / bins.length);
  bins.forEach((count, i) => {
    const bar = el("div");
    bar.style.height = count ? `max(2px, ${count * 100 / peak}%)` : "0";
    bar.title = `${edge(i)}–${edge(i + 1)} DPS · ${count} runs`;
    plot.append(bar);
  });
  const pin = el("i");
  pin.style.left = `${position(raid.dps) * 100}%`;
  plot.append(pin);
  const axis = el("div", undefined, "distribution-axis");
  const outside = raid.dps < low ? "← Below range" : raid.dps > high ? "Above range →" : "";
  axis.append(el("span", textNumber.format(low)), el("span", outside || "DPS"), el("span", textNumber.format(high)));
  chart.append(title, plot, axis);
  return chart;
}

function eventComparison(sim, raid) {
  const box = el("details", undefined, "event-compare");
  box.append(el("summary", "Hits & procs"));
  const filter = el("select");
  filter.setAttribute("aria-label", "Event type");
  const pools = ["Energy", "Mana", "Rage"].filter(name =>
    [sim, raid].some(track => track.events.some(event => event.result === name)));
  for (const label of ["All events", "Melee", "Hemorrhage", "Combo points", ...pools, "Weapon procs"]) {
    filter.add(new Option(label, label));
  }
  const totals = el("div", undefined, "event-totals");
  const panel = el("div", undefined, "event-panel");
  box.append(filter, totals, panel);
  const accepts = e => {
    switch (filter.value) {
      case "All events": return true;
      case "Energy": case "Mana": case "Rage": return e.result === filter.value;
      case "Combo points": return e.result === "CP";
      case "Weapon procs": return ["Gain", "Refresh", "Fade"].includes(e.result);
      default: return e.name === filter.value && e.result !== "CP";
    }
  };
  function render() {
    const events = [...sim.events.map(e => ({...e, sim: true})), ...raid.events]
      .filter(accepts).sort((a,b) => a.at - b.at);
    totals.replaceChildren();
    for (const isSim of [true, false]) {
      const rows = events.filter(e => Boolean(e.sim) === isSim);
      const label = isSim ? "WoWSims" : "Raid log";
      let detail = `${rows.length} events`;
      if (["Melee", "Hemorrhage"].includes(filter.value)) {
        const count = key => rows.filter(e => e.result === key).length;
        detail = `${rows.length} attacks · ${count("Crit")} crit · ${count("Miss")} miss · ${count("Dodge")} dodge`;
      } else if (filter.value === "Combo points" || pools.includes(filter.value)) {
        const gains = new Map();
        for (const row of rows) gains.set(row.name, (gains.get(row.name) ?? 0) + (row.amount ?? 0));
        detail = Array.from(gains, ([name, amount]) => `${name} +${textNumber.format(amount)}`).join(" · ");
      }
      totals.append(el("div", `${label} · ${detail}`));
    }
    const table = el("table");
    const header = table.createTHead().insertRow();
    for (const label of ["Sec", "Source", "Action", "Result", "Amount", "Sim MAP", "Log AP"]) header.append(el("th", label));
    const body = table.createTBody();
    for (const e of events) {
      const row = body.insertRow();
      row.className = e.sim ? "sim-event" : "log-event";
      const amount = e.amount ?? ((e.result === "CP" || pools.includes(e.result)) ? 0 : null);
      const action = entity(e.name, e.entity);
      action.dataset.castTime = time(e.at);
      action.dataset.context = e.result;
      for (const value of [e.at.toFixed(3), e.sim ? "WoWSims" : "Raid log", action, e.result,
        amount == null ? "—" : textNumber.format(amount), e.sim && e.ap ? textNumber.format(e.ap) : "—", !e.sim && e.ap ? textNumber.format(e.ap) : "—"]) {
        row.insertCell().append(value);
      }
    }
    panel.replaceChildren(table);
    panel.scrollTop = 0;
  }
  box.ontoggle = () => { if (box.open && !panel.firstChild) render(); };
  filter.onchange = render;
  return box;
}
