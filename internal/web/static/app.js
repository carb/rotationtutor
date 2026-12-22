"use strict";

const byID = (id) => document.getElementById(id);
const form = byID("setup");
const report = byID("report");
const logStatus = byID("logStatus");
const runStatus = byID("runStatus");
const drop = byID("log").closest("label");
const encounter = byID("encounter");
const player = byID("player");
const target = byID("target");
const analyze = byID("analyze");
const cancel = byID("cancel");
const profile = byID("profile");
const tooltip = byID("tooltip");
const textNumber = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });
const wholeNumber = new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 });

let logFile = null;
let encounters = [];
let readRequest = null;
let analysisRequest = null;

function setStatus(node, text, error = false) {
  node.textContent = text;
  node.classList.toggle("error", error);
}

function enableAnalysis() {
  analyze.disabled = Boolean(analysisRequest) || !logFile || !player.value || !encounters.length;
  cancel.hidden = !analysisRequest;
}

function addOption(select, label, value) {
  select.add(new Option(label, value));
}

function chooseEncounter() {
  const previous = player.value;
  player.replaceChildren();
  target.replaceChildren();
  addOption(target, "Auto · top damage target", "");
  const pull = encounters.find((entry) => entry.index === Number(encounter.value));
  if (pull) {
    for (const unit of pull.players) addOption(player, unit.name, unit.guid);
    for (const unit of pull.targets) addOption(target, unit.name, unit.guid);
    if (pull.players.some((unit) => unit.guid === previous)) player.value = previous;
    const addonName = exportedName();
    if (addonName && !previous) {
      const match = pull.players.find((unit) => unit.name === addonName);
      if (match) player.value = match.guid;
    }
  }
  player.disabled = !pull;
  target.disabled = !pull;
  enableAnalysis();
}

function exportedName() {
  try {
    const input = JSON.parse(byID("export").value || byID("settings").value);
    return input.name || input.player?.name;
  } catch {
    return "";
  }
}

async function request(path, body, signal) {
  const response = await fetch(path, { method: "POST", body, signal });
  const content = await response.json();
  if (!response.ok) throw new Error(content.error || "The server could not complete this request.");
  return content;
}

async function readLog(file) {
  readRequest?.abort();
  analysisRequest?.abort();
  logFile = file;
  encounters = [];
  report.hidden = true;
  encounter.replaceChildren();
  encounter.disabled = true;
  addOption(encounter, "Load a log first", "");
  chooseEncounter();
  byID("filename").textContent = file?.name ?? "Choose a combat log";
  if (!file) return;
  const controller = new AbortController();
  readRequest = controller;
  setStatus(logStatus, "Reading raid encounters…");
  setStatus(runStatus, "");
  try {
    const result = await request("/api/encounters", file, controller.signal);
    if (controller !== readRequest) return;
    encounters = result;
    encounter.replaceChildren();
    for (const pull of encounters) {
      const outcome = pull.kill ? "Kill" : pull.inferredEnd ? "End inferred" : "Wipe";
      addOption(encounter, `${pull.index}. ${pull.name} · ${outcome} · ${time(pull.seconds)}`, pull.index);
    }
    const latestKill = encounters.findLast((pull) => pull.kill);
    encounter.value = (latestKill || encounters.at(-1)).index;
    encounter.disabled = false;
    setStatus(logStatus, `${encounters.length} ${encounters.length === 1 ? "encounter" : "encounters"} found`);
    setStatus(runStatus, "");
    chooseEncounter();
  } catch (error) {
    if (controller === readRequest && error.name !== "AbortError") {
      setStatus(logStatus, error.message, true);
    }
  }
}

byID("log").addEventListener("change", (event) => readLog(event.target.files[0]));
for (const type of ["dragenter", "dragover"]) {
  drop.addEventListener(type, (event) => {
    event.preventDefault();
    drop.classList.add("dragging");
  });
}
drop.addEventListener("dragleave", () => drop.classList.remove("dragging"));
drop.addEventListener("drop", (event) => {
  event.preventDefault();
  drop.classList.remove("dragging");
  readLog(event.dataTransfer.files[0]);
});
encounter.addEventListener("change", chooseEncounter);
cancel.addEventListener("click", () => analysisRequest?.abort());

for (const [fileID, textID] of [["exportFile", "export"], ["settingsFile", "settings"]]) {
  byID(fileID).addEventListener("change", async (event) => {
    const file = event.target.files[0];
    if (!file) return;
    if (file.size > 2 * 1024 * 1024) {
      setStatus(runStatus, "WoWSims JSON files must be 2 MB or smaller.", true);
      return;
    }
    try {
      byID(textID).value = await file.text();
      byID(textID).dispatchEvent(new Event("input"));
    } catch (error) {
      setStatus(runStatus, error.message, true);
    }
  });
}
for (const key of ["export", "settings"]) {
  byID(key).addEventListener("input", () => {
    const name = exportedName();
    const match = Array.from(player.options).find((option) => option.text === name);
    if (match) player.value = match.value;
  });
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!logFile || analyze.disabled) return;
  const character = byID("export").value.trim();
  const settings = byID("settings").value.trim();
  if (!character && !settings) {
    setStatus(runStatus, "Add a character export or full WoWSims JSON.", true);
    byID("export").focus();
    return;
  }
  const controller = new AbortController();
  analysisRequest = controller;
  report.hidden = true;
  enableAnalysis();
  setStatus(runStatus, "Simulating…");
  const data = new FormData();
  data.set("options", JSON.stringify({
    encounter: Number(encounter.value),
    player: player.value,
    target: target.value,
    buffMode: byID("buffMode").value,
    profile: profile.value,
    iterations: Number(byID("iterations").value),
    slice: byID("slice").value,
    mainPoison: Number(byID("mainPoison").value),
    offPoison: Number(byID("offPoison").value),
  }));
  data.set("export", character);
  data.set("settings", settings);
  data.set("log", logFile);
  try {
    const result = await request("/api/analyze", data, controller.signal);
    if (controller.signal.aborted) return;
    render(result);
    setStatus(runStatus, "Complete");
    report.focus();
  } catch (error) {
    setStatus(runStatus, error.name === "AbortError" ? "Analysis canceled." : error.message, error.name !== "AbortError");
  } finally {
    if (analysisRequest === controller) analysisRequest = null;
    enableAnalysis();
  }
});

function time(seconds) {
  const rounded = Math.round(seconds * 10);
  const minutes = Math.floor(rounded / 600);
  const rest = (rounded % 600 / 10).toFixed(1).padStart(4, "0");
  return `${minutes}:${rest}`;
}

function times(values) {
  return (values ?? []).map(time).join(", ");
}

function el(tag, text, cls) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (cls) node.className = cls;
  return node;
}

function metric(label, value, note, style = "") {
  const box = el("div", undefined, `metric ${style}`);
  box.append(el("span", label), el("strong", value), el("small", note));
  return box;
}

function details(label, ...children) {
  const box = el("details", undefined, "report-detail");
  box.append(el("summary", label), ...children);
  return box;
}

function table(columns, rows, style) {
  const box = el("div", undefined, "table-scroll");
  const grid = el("table", undefined, style);
  const head = grid.createTHead().insertRow();
  for (const name of columns) {
    const cell = el("th", name);
    cell.scope = "col";
    head.append(cell);
  }
  const body = grid.createTBody();
  for (const row of rows) {
    const tr = body.insertRow();
    for (const value of row) {
      const cell = tr.insertCell();
      if (value instanceof Node) cell.append(value);
      else cell.textContent = value;
    }
  }
  box.append(grid);
  return box;
}

function finding(entry) {
  const item = el("article", undefined, "finding");
  const line = el("div", undefined, "line");
  const title = el("h3");
  if (entry.entity?.spellId || entry.entity?.itemId) {
    title.append(entity(entry.title, entry.entity));
  } else {
    title.textContent = entry.title;
  }
  line.append(title);
  if (entry.dps) {
    const badge = el("span", `~${textNumber.format(entry.dps)} DPS`, "estimate");
    badge.title = entry.basis;
    line.append(badge);
  }
  item.append(line, el("p", entry.evidence, "evidence"), el("p", entry.practice));
  if (entry.times?.length) {
    const displayed = entry.times.slice(0, 12);
    const suffix = entry.times.length > displayed.length ? ` +${entry.times.length - displayed.length}` : "";
    item.append(el("small", times(displayed) + suffix));
  }
  return item;
}

function render(result) {
  const title = el("h2", result.encounter.name);
  title.id = "reportTitle";
  const heading = el("div", undefined, "report-heading");
  const targetName = result.target.name === result.encounter.name ? "" : ` · ${result.target.name}`;
  const outcome = result.encounter.kill ? "Kill" : result.encounter.inferredEnd ? "End inferred" : "Wipe";
  heading.append(title, el("p", `${result.player.name}${targetName} · ${time(result.encounter.seconds)} · ${outcome}`));

  const metrics = el("div", undefined, "metric-grid");
  const difference = result.actualDps - result.benchmark;
  const signed = difference > 0 ? `+${textNumber.format(difference)}` : textNumber.format(difference);
  metrics.append(
    metric("Target DPS", textNumber.format(result.actualDps), `${textNumber.format(result.allTargetDps)} all targets`),
    metric("WoWSims DPS", textNumber.format(result.benchmark), `${wholeNumber.format(result.iterations)} iterations · SD ${textNumber.format(result.spread)}`, "sim"),
    metric("DPS delta", signed, difference >= 0 ? "At or above sim" : "Below sim", difference >= 0 ? "positive" : "negative"),
  );

  const columns = el("div", undefined, "report-columns");
  const practice = el("section", undefined, "panel");
  const practiceHead = el("div", undefined, "practice-head");
  practiceHead.append(el("h2", "Practice"), el("span", result.profile.label, "muted"));
  practice.append(practiceHead);
  const findings = result.findings ?? [];
  if (findings.length) {
    practice.append(...findings.slice(0, 3).map(finding));
    if (findings.length > 3) practice.append(details(`More findings (${findings.length - 3})`, ...findings.slice(3).map(finding)));
  } else {
    practice.append(el("p", "No findings for this focus.", "muted"));
  }

  const context = el("section", undefined, "panel context");
  context.append(el("h2", "Sim gear"));
  const gear = el("div", undefined, "gear");
  for (const item of result.equipment ?? []) gear.append(entity(item.name, item, true));
  context.append(gear);
  if (result.alternate !== undefined) {
    context.append(el("p", `${result.alternateLabel} · ${textNumber.format(result.alternate)} DPS`, "muted"));
  }
  const assumptions = el("ul");
  for (const text of result.assumptions ?? []) assumptions.append(el("li", text));
  if (findings.some((value) => value.dps)) {
    assumptions.append(el("li", "Each DPS estimate uses a separate sim with one ability disabled. Estimates overlap."));
  }
  context.append(details("Sim assumptions", assumptions));
  columns.append(practice, context);

  const actions = result.actions ?? [];
  const auras = result.auras ?? [];
  const actionRows = actions.map((action) => [
    entity(action.name, action.entity),
    textNumber.format(action.dps),
    textNumber.format(action.benchmark),
    action.tracked ? (action.casts?.length || 0) : "Unmapped",
    textNumber.format(action.simCasts),
    times(action.casts) || "—",
  ]);
  const auraRows = auras.map((aura) => [
    entity(aura.name, { spellId: aura.id }), aura.side,
    `${textNumber.format(aura.coverage * 100)}%`, aura.modeled || "—",
  ]);
  report.replaceChildren(
    heading, metrics, columns,
    details(`Actions (${actions.length})`, table(["Action", "Log DPS", "Sim DPS", "Log casts", "Sim casts", "Cast times"], actionRows, "actions-table")),
    details(`Auras (${auras.length})`, table(["Aura", "Scope", "Uptime", "Sim input"], auraRows)),
  );
  report.hidden = false;
}

const tooltips = new Map();
let activeEntity = null;

function entity(name, ids, iconOnly = false) {
  const kind = ids?.itemId ? "item" : "spell";
  const id = ids?.itemId || ids?.spellId;
  if (!id) return el("span", name);
  const trigger = el("button", undefined, `entity${iconOnly ? " icon-only" : ""}`);
  trigger.type = "button";
  if (iconOnly) trigger.setAttribute("aria-label", name);
  const icon = el("img");
  const iconPath = `/api/artwork/${kind}/${id}`;
  icon.addEventListener("error", () => { icon.src = `${iconPath}?fallback`; }, { once: true });
  icon.src = iconPath;
  icon.alt = "";
  icon.loading = "lazy";
  trigger.append(icon);
  if (!iconOnly) trigger.append(el("span", name));

  const path = `/api/tooltip/${kind}/${id}`;
  const show = async () => {
    activeEntity?.removeAttribute("aria-describedby");
    activeEntity = trigger;
    trigger.setAttribute("aria-describedby", "tooltip");
    placeTooltip(trigger, { name });
    if (!tooltips.has(path)) {
      tooltips.set(path, fetch(path).then((response) => response.ok ? response.json() : null).catch(() => null));
    }
    const data = await tooltips.get(path);
    if (activeEntity === trigger && data) placeTooltip(trigger, data);
  };
  trigger.addEventListener("pointerenter", show);
  trigger.addEventListener("focus", show);
  trigger.addEventListener("pointerleave", hideTooltip);
  trigger.addEventListener("blur", hideTooltip);
  trigger.addEventListener("click", show);
  return trigger;
}

function placeTooltip(trigger, content) {
  const title = el("strong", content.name);
  if (content.quality) title.dataset.quality = content.quality;
  tooltip.replaceChildren(title, ...(content.details ?? []).map((line) => el("p", line)));
  tooltip.hidden = false;
  const rect = trigger.getBoundingClientRect();
  const left = Math.max(8, Math.min(rect.left, window.innerWidth - tooltip.offsetWidth - 8));
  const top = rect.bottom + tooltip.offsetHeight + 8 < window.innerHeight
    ? rect.bottom + 5 : Math.max(8, rect.top - tooltip.offsetHeight - 5);
  tooltip.style.left = `${left}px`;
  tooltip.style.top = `${top}px`;
}

function hideTooltip() {
  activeEntity?.removeAttribute("aria-describedby");
  activeEntity = null;
  tooltip.hidden = true;
}

window.addEventListener("scroll", hideTooltip, true);
window.addEventListener("resize", hideTooltip);
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") hideTooltip();
});
document.addEventListener("pointerdown", (event) => {
  if (activeEntity && !activeEntity.contains(event.target)) hideTooltip();
});

for (const key of ["mainPoison", "offPoison"]) {
  const select = byID(key);
  select.addEventListener("change", () => {
    const id = Number(select.value);
    byID(key + "Tip").replaceChildren(...(id ? [entity(select.selectedOptions[0].text, {itemId: id}, true)] : []));
  });
}

const profileKey = "rotationtutor.profile";
profile.addEventListener("change", () => {
  try { localStorage.setItem(profileKey, profile.value); } catch { /* storage is optional */ }
});
fetch("/api/profiles").then((response) => response.ok ? response.json() : []).then((profiles) => {
  if (!profiles.length) return;
  let selected = profile.value;
  try { selected = localStorage.getItem(profileKey) || selected; } catch { /* storage is optional */ }
  profile.replaceChildren(...profiles.map((entry) => new Option(entry.label, entry.id)));
  if (profiles.some((entry) => entry.id === selected)) profile.value = selected;
}).catch(() => {});
