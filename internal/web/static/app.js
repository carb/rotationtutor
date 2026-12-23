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
const inputs = byID("inputs");
const tooltip = byID("tooltip");
const textNumber = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });
const wholeNumber = new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 });

let logFile = null;
let imported = null;
let encounters = [];
let readRequest = null;
let analysisRequest = null;
let inputRevision = 0;
let reportRevision = -1;
let activeView = preference("view", "practice");

function preference(key, fallback) {
  try { return localStorage.getItem("rotationtutor." + key) ?? fallback; }
  catch { return fallback; }
}

function savePreference(key, value) {
  try { localStorage.setItem("rotationtutor." + key, value); }
  catch { /* Storage is optional. */ }
}

function inputsChanged() {
  inputRevision++;
  if (!report.hidden && !analysisRequest && inputRevision !== reportRevision) setStatus(runStatus, "Inputs changed");
}

byID("analyzeKey").textContent = /Mac/.test(navigator.platform) ? "⌘↵" : "Ctrl+↵";
document.addEventListener("keydown", (event) => {
  if (event.key !== "Enter" || !(event.metaKey || event.ctrlKey) || event.repeat || event.isComposing || analyze.disabled) return;
  event.preventDefault();
  form.requestSubmit(analyze);
});

function setStatus(node, text, error = false) {
  node.textContent = text;
  node.classList.toggle("error", error);
}

function enableAnalysis() {
  analyze.disabled = Boolean(analysisRequest) || (!logFile && !imported) || !player.value || !encounters.length;
  cancel.hidden = !analysisRequest;
}

function addOption(select, label, value) {
  select.add(new Option(label, value));
}

function chooseEncounter() {
  const previous = player.value;
  const previousTarget = target.value;
  player.replaceChildren();
  target.replaceChildren();
  addOption(target, "Auto (damage)", "");
  const pull = encounters.find((entry) => entry.index === Number(encounter.value));
  const preview = byID("versionPreview");
  preview.replaceChildren();
  preview.hidden = !pull?.compatibility?.risk;
  if (!preview.hidden) preview.append(dataVersion(pull));
  if (pull) {
    for (const unit of pull.players) addOption(player, unit.name, unit.guid);
    for (const unit of pull.targets) addOption(target, unit.name, unit.guid);
    if (pull.players.some((unit) => unit.guid === previous)) player.value = previous;
    if (pull.targets.some((unit) => unit.guid === previousTarget)) target.value = previousTarget;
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
  readRequest = null;
  analysisRequest?.abort();
  const link = typeof file === "string" ? file : "";
  imported = null;
  const buffs = byID("buffMode");
  buffs.querySelector('[value="raid"]').hidden = !link;
  if (buffs.value !== "export") buffs.value = link ? "raid" : "observed";
  logFile = link ? null : file;
  byID("reportBuild").hidden = true;
  if (!link) byID("wclURL").value = "";
  if (link) byID("log").value = "";
  inputsChanged();
  hideTooltip();
  encounters = [];
  report.hidden = true;
  encounter.replaceChildren();
  encounter.disabled = true;
  addOption(encounter, "Load a log first", "");
  chooseEncounter();
  byID("filename").textContent = file?.name ?? "Choose combat log";
  byID("inputFile").textContent = file?.name ?? "";
  if (!file) return;
  const controller = new AbortController();
  readRequest = controller;
  setStatus(logStatus, link ? "Importing Warcraft Logs…" : "Reading raid encounters…");
  setStatus(runStatus, "");
  try {
    const result = await request(link ? "/api/wcl" : "/api/encounters", file, controller.signal);
    if (controller !== readRequest) return;
    if (link) {
      imported = result;
      byID("inputFile").textContent = result.code;
      byID("filename").textContent = "Choose combat log";
      byID("race").value = "";
      byID("talents").value = "";
    }
    encounters = link ? [result.encounter] : result;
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
    if (imported) {
      if (imported.player) player.value = imported.player;
      selectBuild();
    }
  } catch (error) {
    if (controller === readRequest && error.name !== "AbortError") {
      setStatus(logStatus, error.message, true);
    }
  }
}

function selectBuild() {
  if (!imported) return;
  const gear = imported.gear[player.value];
  byID("reportBuild").hidden = !gear;
  byID("useGear").checked = Boolean(gear);
  byID("buildFields").hidden = !gear;
  byID("race").value = imported.races?.[player.value] || "";
  byID("talents").value = imported.talents[player.value] || "";
  let status = "Gear unavailable · load WoWSims JSON";
  if (gear) status = byID("talents").value ? "Gear and talents loaded · select race" : "Gear loaded · select race and talents";
  if (gear && byID("talents").value && byID("race").value) status = "Gear · talents · race from cast";
  setStatus(logStatus, imported.code + " · " + status);
}

player.addEventListener("change", selectBuild);
byID("useGear").addEventListener("change", () => {
  byID("buildFields").hidden = !byID("useGear").checked;
  if (imported) setStatus(logStatus, imported.code + (byID("useGear").checked ? " · Report gear" : " · WoWSims JSON"));
  inputsChanged();
});
for (const key of ["race", "talents"]) byID(key).addEventListener("input", inputsChanged);
byID("race").addEventListener("change", () => {
  if (imported) setStatus(logStatus, imported.code + " · Report gear");
});
byID("importWCL").addEventListener("click", () => {
  const url = byID("wclURL").value.trim();
  if (url) readLog(url);
  else byID("wclURL").focus();
});
byID("wclURL").addEventListener("keydown", event => {
  if (event.key === "Enter") {
    event.preventDefault();
    byID("importWCL").click();
  }
});
byID("wclURL").addEventListener("input", () => {
  if (imported || (readRequest && !logFile)) {
    const value = byID("wclURL").value;
    readLog(null);
    byID("wclURL").value = value;
    setStatus(logStatus, "");
  }
});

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
for (const id of ["encounter", "player", "target", "buffMode", "iterations", "slice", "mainPoison", "offPoison"]) {
  byID(id).addEventListener("change", inputsChanged);
}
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
    if (match && !imported) player.value = match.value;
    if (imported && byID(key).value.trim()) {
      byID("useGear").checked = false;
      byID("buildFields").hidden = true;
      setStatus(logStatus, imported.code + " · WoWSims JSON");
    }
    inputsChanged();
  });
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (analyze.disabled) return;
  let character = byID("export").value.trim();
  if (imported && byID("useGear").checked) {
    const race = byID("race").value;
    const talents = byID("talents").value.trim();
    if (!race || !talents) {
      inputs.open = true;
      setStatus(runStatus, "Select race and enter the Forever talent string, or load WoWSims JSON.", true);
      byID(race ? "talents" : "race").focus();
      return;
    }
    character = JSON.stringify({name: player.selectedOptions[0].text, class: "rogue", race, talents,
      gear: {items: imported.gear[player.value]}});
  }
  const settings = byID("settings").value.trim();
  if (!character && !settings) {
    setStatus(runStatus, "Add a character export or full WoWSims JSON.", true);
    inputs.open = true;
    byID("export").focus();
    return;
  }
  const controller = new AbortController();
  analysisRequest = controller;
  const revision = inputRevision;
  hideTooltip();
  enableAnalysis();
  setStatus(runStatus, "Simulating…");
  const data = new FormData();
  data.set("options", JSON.stringify({
    encounter: Number(encounter.value),
    player: player.value,
    target: target.value,
    buffMode: byID("buffMode").value,

    iterations: Number(byID("iterations").value),
    slice: byID("slice").value,
    mainPoison: Number(byID("mainPoison").value),
    offPoison: Number(byID("offPoison").value),
  }));
  data.set("export", character);
  data.set("settings", settings);
  if (imported) data.set("import", imported.key);
  else data.set("log", logFile);
  try {
    const result = await request("/api/analyze", data, controller.signal);
    if (controller.signal.aborted) return;
    render(result);
    reportRevision = revision;
    if (revision === inputRevision) {
      inputs.open = false;
      setStatus(runStatus, "");
      report.focus();
    } else {
      setStatus(runStatus, "Inputs changed");
    }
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
  box.append(el("span", label), el("strong", value));
  if (note) box.append(el("small", note));
  return box;
}

function dataTable(label, columns, records, defaultSort, style) {
  const section = el("div");
  const search = el("input", undefined, "table-search");
  search.type = "search";
  search.placeholder = `Filter ${label.toLowerCase()}`;
  search.setAttribute("aria-label", search.placeholder);
  const count = el("output", "", "muted");
  count.setAttribute("aria-live", "polite");
  const toolbar = el("div", undefined, "table-tools");
  toolbar.append(search, count);

  const box = el("div", undefined, "table-scroll");
  const grid = el("table", undefined, style);
  grid.setAttribute("aria-label", label);
  const head = grid.createTHead().insertRow();
  const body = grid.createTBody();
  let sort = defaultSort;
  let ascending = false;
  const headers = columns.map((column, index) => {
    const cell = el("th");
    cell.scope = "col";
    const title = el("button", column.label, "sort-button");
    title.type = "button";
    const mark = el("span", "", "sort-indicator");
    mark.setAttribute("aria-hidden", "true");
    title.append(mark);
    title.addEventListener("click", () => {
      ascending = sort === index ? !ascending : !column.number;
      sort = index;
      paint();
    });
    cell.append(title);
    head.append(cell);
    return { cell, mark };
  });

  function paint() {
    for (const [index, {cell, mark}] of headers.entries()) {
      if (sort === index) cell.setAttribute("aria-sort", ascending ? "ascending" : "descending");
      else cell.removeAttribute("aria-sort");
      mark.textContent = sort === index ? (ascending ? "↑" : "↓") : "";
    }
    const query = search.value.trim().toLocaleLowerCase();
    const column = columns[sort];
    const filtered = records.filter((item) => item.name.toLocaleLowerCase().includes(query));
    filtered.sort((a,b) => {
      const x = column.value(a);
      const y = column.value(b);
      if (x == null) return y == null ? 0 : 1;
      if (y == null) return -1;
      const order = column.number ? x - y : String(x).localeCompare(String(y));
      return (ascending ? order : -order) || a.name.localeCompare(b.name);
    });
    count.textContent = query ? `${filtered.length} / ${records.length}` : `${records.length}`;
    body.replaceChildren();
    for (const item of filtered) {
      const row = body.insertRow();
      for (const column of columns) {
        const cell = row.insertCell();
        const value = column.display ? column.display(item) : column.value(item);
        if (value instanceof Node) cell.append(value);
        else cell.textContent = value ?? "—";
      }
    }
    if (!filtered.length) {
      const cell = body.insertRow().insertCell();
      cell.colSpan = columns.length;
      cell.textContent = "No matches";
      cell.className = "muted";
    }
  }

  search.addEventListener("input", paint);
  paint();
  box.append(grid);
  section.append(toolbar, box);
  return section;
}

function reportTabs(views) {
  const group = el("div");
  const list = el("div", undefined, "report-tabs");
  list.setAttribute("role", "tablist");
  list.setAttribute("aria-label", "Report views");
  const tabs = views.map(([key, label, content]) => {
    const tab = el("button", label, "report-tab");
    tab.type = "button";
    tab.id = `tab-${key}`;
    tab.setAttribute("role", "tab");
    tab.setAttribute("aria-controls", `view-${key}`);

    const panel = el("section", undefined, "report-view");
    panel.id = `view-${key}`;
    panel.setAttribute("role", "tabpanel");
    panel.setAttribute("aria-labelledby", tab.id);
    panel.tabIndex = 0;
    if (typeof content !== "function") panel.append(content);
    list.append(tab);
    return {key, tab, panel, content};
  });

  function activate(index, focus = false) {
    for (const [i, {tab, panel, content}] of tabs.entries()) {
      const selected = index === i;
      tab.setAttribute("aria-selected", String(selected));
      tab.tabIndex = selected ? 0 : -1;
      if (selected && typeof content === "function" && !panel.firstChild) panel.append(content());
      panel.hidden = !selected;
    }
    activeView = tabs[index].key;
    savePreference("view", activeView);
    hideTooltip();
    if (focus) tabs[index].tab.focus();
  }

  for (const [index, {tab}] of tabs.entries()) {
    tab.addEventListener("click", () => activate(index));
    tab.addEventListener("keydown", (event) => {
      const movement = { ArrowLeft: (index + tabs.length - 1) % tabs.length,
        ArrowRight: (index + 1) % tabs.length, Home: 0, End: tabs.length - 1 };
      if (!Object.hasOwn(movement, event.key)) return;
      event.preventDefault();
      activate(movement[event.key], true);
    });
  }
  group.append(list, ...tabs.map(({panel}) => panel));
  activate(Math.max(0, tabs.findIndex(({key}) => key === activeView)));
  return group;
}

function measurements(metrics) {
  const measures = el("dl", undefined, "measures");
  for (const metric of metrics) {
    const pair = el("div", undefined, "measure");
    const renderValue = (value) => textNumber.format(value) + (metric.unit ?? "");
    const value = el("dd", renderValue(metric.value));
    if (metric.reference !== undefined) {
      const reference = metric.referenceLabel ? ` ${metric.referenceLabel}` : "";
      value.append(el("span", ` / ${renderValue(metric.reference)}${reference}`, "measure-reference"));
    }
    pair.append(el("dt", metric.label), value);
    measures.append(pair);
  }

  return measures;
}

function finding(entry) {
  const item = el("li", undefined, "finding");
  const title = el("h3", undefined, "finding-title");
  title.append(entity(entry.title, entry.entity));

  const measures = measurements(entry.metrics ?? []);

  const estimate = el("div", entry.dps ? `~${textNumber.format(entry.dps)} DPS` : "", "estimate");
  item.append(title, measures, estimate);
  if (entry.times?.length) {
    const displayed = entry.times.slice(0, 12);
    const suffix = entry.times.length > displayed.length ? ` +${entry.times.length - displayed.length}` : "";
    item.append(el("div", times(displayed) + suffix, "finding-times"));
  }
  return item;
}

function dataVersion({log, compatibility: sim}) {
  const details = el("details", undefined, "data-version");
  const difference = Math.abs(sim.days);
  const gap = difference ? `${difference}d ${sim.days > 0 ? "before" : "after"} sim snapshot` : "";
  const warning = {
    branch: "Game version mismatch",
    patch: "Patch difference",
    date: "Log " + gap,
    unknown: "Log version unavailable",
  }[sim.risk];
  details.dataset.risk = sim.risk || "";
  const label = warning ? warning + " · Item and ability stats may differ" : "Log · " + (log.date || log.build);
  details.append(el("summary", label));
  const rows = el("div");
  const date = log.date ? log.date + (log.utc ? " UTC" : "") : "Date unknown";
  rows.append(el("span", `Log · ${date} · ${log.build || "Patch unknown"}`));
  rows.append(el("span", `WoWSims · ${sim.date} · ${sim.revision.slice(0, 8)}`));
  for (const data of sim.data) {
    const group = data.groups ? data.groups + " · " : "";
    rows.append(el("span", group + data.build + (data.hotfix ? " · Hotfix " + data.hotfix : "")));
  }
  details.append(rows);
  return details;
}

const baseProfile = tooltipProfile();
let reportProfile = baseProfile;

function render(result) {
  hideTooltip();
  reportProfile = result.tooltipPlayer ? tooltipProfile(result.tooltipPlayer) : baseProfile;
  const title = el("h2", result.encounter.name);
  title.id = "reportTitle";
  const heading = el("div", undefined, "report-heading");
  const targetName = result.target.name === result.encounter.name ? "" : ` · ${result.target.name}`;
  const outcome = result.encounter.kill ? "Kill" : result.encounter.inferredEnd ? "End inferred" : "Wipe";
  heading.append(title, el("p", `${result.player.name}${targetName} · ${time(result.encounter.seconds)} · ${outcome}`));

  if (result.encounter.compatibility) {
    heading.append(dataVersion(result.encounter));
    if (Number(encounter.value) === result.encounter.index) byID("versionPreview").hidden = true;
  }

  const metrics = el("div", undefined, "metric-grid");
  const difference = result.actualDps - result.benchmark;
  const signed = difference > 0 ? `+${textNumber.format(difference)}` : textNumber.format(difference);
  metrics.append(
    metric("Target DPS", textNumber.format(result.actualDps), `${textNumber.format(result.allTargetDps)} all targets`),
    metric("WoWSims DPS", textNumber.format(result.benchmark), `${wholeNumber.format(result.iterations)} iterations · SD ${textNumber.format(result.spread)}`, "sim"),
    metric("DPS delta", signed, `${byID("buffMode").selectedOptions[0].textContent} · ${wholeNumber.format(result.atOrAbove)} runs ≥ log`, difference >= 0 ? "positive" : "negative"),
  );

  const practice = el("div");
  const profile = el("select");
  profile.id = "profile";
  profile.setAttribute("aria-label", "Review focus");
  const profileLabel = el("label", "Focus");
  profileLabel.htmlFor = profile.id;
  const profileBar = el("div", undefined, "practice-head");
  profileBar.append(profileLabel, profile);
  const findings = el("ul", undefined, "findings");
  const empty = el("p", "No findings", "muted");
  const allPractice = result.practice;
  for (const view of allPractice) addOption(profile, view.profile.label, view.profile.id);
  const preferred = preference("profile", allPractice[0].profile.id);
  if (allPractice.some((view) => view.profile.id === preferred)) profile.value = preferred;
  function showPractice() {
    const selected = allPractice.find((view) => view.profile.id === profile.value);
    const rows = selected?.findings ?? [];
    hideTooltip();
    findings.replaceChildren(...rows.map(finding));
    findings.hidden = !rows.length;
    empty.hidden = Boolean(rows.length);
  }
  profile.addEventListener("change", () => {
    savePreference("profile", profile.value);
    showPractice();
  });
  practice.append(profileBar, findings, empty);
  showPractice();

  const actions = result.actions ?? [];
  const auras = [...(result.auras ?? []), ...(result.inputs ?? []).map(input => ({
    ...input, side: "Sim", modeled: input.source
  }))];
  const actionTable = dataTable("Actions", [
    {label: "Action", value: (a) => a.name, display: (a) => entity(a.name, a.entity)},
    {label: "Log DPS", number: true, value: (a) => a.dps, display: (a) => textNumber.format(a.dps)},
    {label: "Sim DPS", number: true, value: (a) => a.benchmark, display: (a) => textNumber.format(a.benchmark)},
    {label: "Log casts", number: true, value: (a) => a.tracked ? (a.casts?.length ?? 0) : null,
      display: (a) => a.tracked ? (a.casts?.length ?? 0) : "Unmapped"},
    {label: "Sim casts", number: true, value: (a) => a.simCasts, display: (a) => textNumber.format(a.simCasts)},
    {label: "Cast times", number: true, value: (a) => a.casts?.[0], display: (a) => times(a.casts) || "—"},
  ], actions, 1, "actions-table");
  const auraTable = dataTable("Auras", [
    {label: "Aura", value: (a) => a.name, display: auraEntity},
    {label: "Scope", value: (a) => a.side},
    {label: "Uptime", number: true, value: (a) => a.coverage, display: (a) => a.coverage == null ? "—" : `${textNumber.format(a.coverage * 100)}%`},
    {label: "Pre-pull", number: true, value: (a) => a.prepull,
      display: (a) => a.prepull == null ? "—" : (a.estimated ? "≈ " : "") + a.prepull.toFixed(2) + "s"},
    {label: "Sim input", value: (a) => a.modeled},
  ], auras, 2, "auras-table");

  const gear = el("div", undefined, "gear");
  const gearStrip = el("section", undefined, "gear-strip");
  const gearHeading = el("h3", "Sim gear");
  gearHeading.id = "gear-title";
  gearStrip.setAttribute("aria-labelledby", gearHeading.id);
  gearStrip.append(gearHeading, gear);
  for (const item of result.equipment ?? []) gear.append(entity(item.name, item, true));
  const workspace = reportTabs([
    ["practice", "Practice", practice],
    ["actions", "Actions", actionTable],
    ["auras", "Auras", auraTable],
    ["timeline", "Timeline", () => timelineView(result)],
  ]);

  report.replaceChildren(heading, metrics, gearStrip, workspace);
  report.hidden = false;
}

const tooltips = new Map();
let activeEntity = null;

function auraEntity(aura) {
  const node = entity(aura.name, aura.entity ?? {spellId: aura.id}, false, baseProfile);
  if (aura.side !== "Sim") node.dataset.aura = aura.personal ? "personal" : "external";
  const context = [aura.side];
  if (aura.coverage != null) context.push(`${textNumber.format(aura.coverage * 100)}% · ${textNumber.format(aura.seconds)}s`);
  if (aura.modeled) context.push(aura.modeled);
  node.dataset.context = context.join(" · ");
  return node;
}

function tooltipData(kind, id) {
  const path = `/api/tooltip/${kind}/${id}`;
  if (!tooltips.has(path)) {
    tooltips.set(path, fetch(path, {cache: "no-cache"}).then(response => response.ok ? response.json() : null).catch(() => null));
  }
  return tooltips.get(path);
}

function entity(name, ids, iconOnly = false, profile = reportProfile) {
  const kind = ids?.itemId ? "item" : "spell";
  const id = ids?.itemId || profile.procParent(ids?.spellId);
  if (!Number.isSafeInteger(id) || id <= 0 || (kind === "spell" && id === 1)) return el("span", name);
  const trigger = el("a", undefined, `entity${iconOnly ? " icon-only" : ""}`);
  trigger.href = `https://www.wowhead.com/forever/${kind}=${id}`;
  trigger.target = "_blank";
  trigger.rel = "noopener noreferrer";
  if (iconOnly) trigger.setAttribute("aria-label", name);
  if (ids.quality) trigger.dataset.quality = ids.quality;
  if (ids.enchant) trigger.dataset.enchant = ids.enchant;
  trigger.dataset.id = id;
  const icon = el("img");
  const iconPath = `/api/artwork/${kind}/${id}`;
  icon.addEventListener("error", () => { icon.src = `${iconPath}?fallback`; }, { once: true });
  icon.src = iconPath;
  icon.alt = "";
  icon.loading = "lazy";
  trigger.append(icon);
  if (!iconOnly) trigger.append(el("span", name));

  const show = async () => {
    activeEntity?.removeAttribute("aria-describedby");
    activeEntity = trigger;
    trigger.setAttribute("aria-describedby", "tooltip");
    placeTooltip(trigger, { name });
    const [data, enchant] = await Promise.all([tooltipData(kind, id),
      ids.enchantSpell && tooltipData("spell", ids.enchantSpell)]);
    if (activeEntity === trigger && trigger.isConnected && data) {
      placeTooltip(trigger, {...data, name: data.name || name, enchant});
    }
  };
  trigger.addEventListener("pointerenter", show);
  trigger.addEventListener("focus", show);
  trigger.addEventListener("pointerleave", hideTooltip);
  trigger.addEventListener("blur", hideTooltip);
  trigger.addEventListener("click", hideTooltip);
  return trigger;
}

function placeTooltip(trigger, content) {
  const title = el("strong", content.name);
  if (content.quality) title.dataset.quality = content.quality;
  if (trigger.dataset.castTime) title.append(el("small", " · " + trigger.dataset.castTime));
  const {context, enchant, aura, id} = trigger.dataset;
  const player = aura === "external" || !report.contains(trigger) ? baseProfile : reportProfile;
  tooltip.replaceChildren(title);
  for (const {style, text, right} of tooltipLines(content, player, Number(id), Boolean(aura))) {
    const line = el("p", text, style);
    if (right) line.append(el("span", right));
    tooltip.append(line);
  }
  if (enchant) tooltip.append(el("p", enchant, "enchant"));
  if (content.enchant?.spell?.d) {
    tooltip.append(el("p", wowTooltips.renderTooltipText(content.enchant.spell.d, player), "effect"));
  }
  const {pool, balance} = trigger.dataset;
  if (balance && trigger.closest(".timeline-scroll")?.dataset.mode !== pool) {
    tooltip.append(el("p", balance, "context"));
  }
  if (context) tooltip.append(el("p", context, "context"));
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
