// @harness/notices: what an agent keeps to reach a person, and how each way
// it reaches them draws it. A notice is a record of kind "notice" whose body
// is a Notice. Its title and body are plain text that every way can show.
// Its blocks are the designed part: figures, a split of weights, rows and
// text, which an email draws in full and a push leaves out.
//
//   import { email, type Notice } from "@harness/notices";
//   const n: Notice = { title: "Move KMLM to cash", body: "It flips at the close", level: "act",
//     blocks: [{ type: "split", label: "KMLM at the close", parts: [{ label: "TQQQ", weight: 0.34 }] }] };
//   email(n) // { subject, html, text }
//
// An Activity is a Live Activity on the person's phones, a record of kind
// "activity" at activity/<user>/<name>. Each version the agent writes
// starts it, updates it or ends it, and the Lock Screen draws its title and
// blocks.

// Level is how hard a notice interrupts. act is something to do or know
// before the next session: the phone alerts with sound. fyi arrives without
// a sound and waits in the list.
export type Level = "act" | "fyi";

// Tone colours a value: up (moss) and down (red) for a move, as glud.app
// draws them, signal for what waits on the person, and failed for what
// broke. A value without one is plain ink.
export type Tone = "up" | "down" | "signal" | "failed";

export interface Figure {
  label: string;
  // Formatted as it should read, such as "$412.08" or "21.4".
  value: string;
  // The move under it, such as "+1.2%". With one, the tone colours the move
  // and the value stays ink.
  change?: string;
  tone?: Tone;
}

export interface Part {
  label: string;
  // The fraction of the whole, from 0 to 1. Parts that sum under 1 leave
  // the rest blank.
  weight: number;
  tone?: Tone;
}

export interface Row {
  label: string;
  value?: string;
  // A short line under the label.
  note?: string;
  tone?: Tone;
}

export type Block =
  // A line of up to four numbers, each the point of its cell.
  | { type: "figures"; figures: Figure[] }
  // A bar split by weight, such as a mix of funds.
  | { type: "split"; label?: string; parts: Part[] }
  // A list, one row per thing, with its value at the end.
  | { type: "rows"; label?: string; rows: Row[] }
  // What happened or happens in order, each at its time as it should read,
  // such as "3:45 PM" or "Dec 2".
  | { type: "timeline"; label?: string; items: Event[] }
  // Two or more things side by side: a column each, a row per measure.
  | { type: "compare"; label?: string; columns: string[]; rows: Measure[] }
  // A line of values in order, such as closes, with the span it covers at
  // either end. An email shows its first and last values.
  | { type: "chart"; label?: string; points: number[]; from?: string; to?: string; tone?: Tone }
  // A short paragraph.
  | { type: "text"; text: string };

export interface Event {
  // The time as it should read.
  at: string;
  label: string;
  note?: string;
  tone?: Tone;
}

export interface Measure {
  label: string;
  // One value for each column, as it should read.
  values: string[];
  tone?: Tone;
}

export interface Notice {
  // At most 80 characters.
  title: string;
  // One or two plain lines.
  body: string;
  // act when unset.
  level?: Level;
  blocks?: Block[];
  // The one place to go next, on glud.app.
  link?: { label: string; url: string };
  // The day, YYYY-MM-DD, whose take's decision the notice is about. The
  // phone shows Done and Not today under it, which keep the person's choice
  // at choice/<user>/<day>. Only an act notice has one.
  decision_day?: string;
}

// Activity is one version of a Live Activity. live starts it, or updates
// it while it shows, and ended ends it. The Lock Screen draws the title and
// up to two blocks: figures, a split, rows (the first three) or text.
export interface Activity {
  state: "live" | "ended";
  // At most 60 characters.
  title: string;
  blocks?: Block[];
  // When the phone dims it unless a newer version comes first, as an ISO time.
  staleAt?: string;
}

export interface Email {
  subject: string;
  html: string;
  text: string;
}

const maxFigures = 4;
const maxRows = 12;
const maxParts = 8;
const maxColumns = 4;
const maxPoints = 500;

// check throws on a notice no way can draw.
export function check(n: Notice): void {
  if (typeof n?.title !== "string" || n.title.trim() === "") throw new Error("a notice needs a title");
  if (n.title.length > 80) throw new Error("a notice's title is at most 80 characters");
  if (typeof n.body !== "string") throw new Error("a notice's body is plain text");
  if (n.level !== undefined && n.level !== "act" && n.level !== "fyi") throw new Error(`level is "act" or "fyi", not ${JSON.stringify(n.level)}`);
  if (n.decision_day !== undefined) {
    if (typeof n.decision_day !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(n.decision_day)) throw new Error("decision_day is a day, YYYY-MM-DD");
    if (n.level === "fyi") throw new Error("an fyi notice names no decision");
  }
  if (n.link !== undefined && !/^https:\/\/([a-z0-9-]+\.)*glud\.app(\/|$)/.test(n.link?.url ?? "")) {
    throw new Error("a notice links only to glud.app");
  }
  for (const b of n.blocks ?? []) {
    switch (b?.type) {
      case "figures":
        if (!Array.isArray(b.figures) || b.figures.length === 0 || b.figures.length > maxFigures) {
          throw new Error(`figures holds 1 to ${maxFigures} figures`);
        }
        break;
      case "split":
        if (!Array.isArray(b.parts) || b.parts.length === 0 || b.parts.length > maxParts) throw new Error(`a split holds 1 to ${maxParts} parts`);
        if (b.parts.some((p) => !(p.weight >= 0)) || sum(b.parts) > 1.0001) throw new Error("a split's weights are fractions that sum to at most 1");
        break;
      case "rows":
        if (!Array.isArray(b.rows) || b.rows.length === 0 || b.rows.length > maxRows) throw new Error(`rows holds 1 to ${maxRows} rows`);
        break;
      case "timeline":
        if (!Array.isArray(b.items) || b.items.length === 0 || b.items.length > maxRows) throw new Error(`a timeline holds 1 to ${maxRows} items`);
        break;
      case "compare":
        if (!Array.isArray(b.columns) || b.columns.length < 2 || b.columns.length > maxColumns) throw new Error(`a comparison has 2 to ${maxColumns} columns`);
        if (!Array.isArray(b.rows) || b.rows.length === 0 || b.rows.length > maxRows) throw new Error(`a comparison holds 1 to ${maxRows} rows`);
        if (b.rows.some((r) => !Array.isArray(r.values) || r.values.length !== b.columns.length)) throw new Error("each row of a comparison has one value for each column");
        break;
      case "chart":
        if (!Array.isArray(b.points) || b.points.length < 2 || b.points.length > maxPoints) throw new Error(`a chart holds 2 to ${maxPoints} points`);
        if (b.points.some((v) => typeof v !== "number" || !Number.isFinite(v))) throw new Error("a chart's points are numbers");
        break;
      case "text":
        if (typeof b.text !== "string") throw new Error("a text block holds text");
        break;
      default:
        throw new Error(`unknown block ${JSON.stringify((b as { type?: unknown })?.type)}: figures, split, rows, timeline, compare, chart or text`);
    }
  }
}

// email draws n as an email: an HTML part in glud's paper and ink, which
// turns to Dusk where the mail app follows the system's dark mode, and a
// plain text part with the same content.
export function email(n: Notice): Email {
  check(n);
  return { subject: n.title, html: html(n), text: text(n) };
}

// The paper and ink tokens of @harness/ui, as hex, since mail apps do not read
// oklch.
const light = {
  paper: "#fcf9f4", line: "#e7dfd3", ink: "#1e1813", ink1: "#382b21", ink2: "#73533d", link: "#4644c2",
  up: "#4d7a3a", down: "#a61b1c", signal: "#b5390e", failed: "#a61b1c", blank: "#efeae1",
};
const dark = {
  paper: "#1d1c1a", line: "#3a3732", ink: "#f3efe7", ink1: "#e1dcd2", ink2: "#b5aea1", link: "#99a4f0",
  up: "#8ebb75", down: "#ee6b6b", signal: "#f59b66", failed: "#ee6b6b", blank: "#2d2a26",
};
// Parts without a tone take the series pigments in chart order, as
// @harness/ui's series: cobalt, plum, pine, clay, moss.
const series = { light: ["#395fcf", "#8a4a8f", "#2f6e62", "#b5654a", "#4d7a3a"], dark: ["#809cf0", "#c690cb", "#6fb3a5", "#e09a7e", "#8ebb75"] };

const font = `Geist,-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif`;

function html(n: Notice): string {
  const blocks = (n.blocks ?? []).map(block).join("");
  const link = n.link ? `<p style="margin:28px 0 0;font-size:14px"><a class="link" href="${esc(n.link.url)}" style="color:${light.link};text-decoration:none">${esc(n.link.label)}</a></p>` : "";
  return `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark"><meta name="supported-color-schemes" content="light dark"><title>${esc(n.title)}</title>
<link href="https://fonts.googleapis.com/css2?family=Geist:wght@400;500&display=swap" rel="stylesheet">
<style>${style()}</style></head>
<body class="paper" style="margin:0;padding:0;background:${light.paper};color:${light.ink};font-family:${font};-webkit-font-smoothing:antialiased">
<div style="display:none;max-height:0;overflow:hidden">${esc(n.body)}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" class="paper" style="background:${light.paper}"><tr><td align="center" style="padding:32px 20px 40px">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px"><tr><td>
<p class="ink2" style="margin:0 0 24px;font-size:13px;font-weight:500;color:${light.ink2}">glud</p>
<h1 class="ink" style="margin:0;font-size:20px;line-height:28px;font-weight:500;letter-spacing:-0.01em;color:${light.ink}">${esc(n.title)}</h1>
${n.body ? `<p class="ink1" style="margin:8px 0 0;font-size:15px;line-height:23px;color:${light.ink1}">${lines(n.body)}</p>` : ""}
${blocks}${link}
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-top:40px"><tr>
<td class="ink2 rule" style="padding-top:16px;border-top:1px solid ${light.line};font-size:12px;line-height:18px;color:${light.ink2}">Your glud agent</td>
<td align="right" class="rule" style="padding-top:16px;border-top:1px solid ${light.line};font-size:12px;line-height:18px"><a class="ink2" href="https://glud.app/settings" style="color:${light.ink2};text-decoration:none">Notices</a></td></tr></table>
</td></tr></table></td></tr></table></body></html>`;
}

// style turns each class to its Dusk ink where the mail app follows dark
// mode. The inline styles are the light ones, which Gmail keeps.
function style(): string {
  const d = dark;
  const rules = [
    `.paper{background:${d.paper}!important}`,
    `.ink{color:${d.ink}!important}`, `.ink1{color:${d.ink1}!important}`, `.ink2{color:${d.ink2}!important}`,
    `.link{color:${d.link}!important}`, `.rule{border-color:${d.line}!important}`,
    `.blank{background:${d.blank}!important}`,
    ...(["up", "down", "signal", "failed"] as const).map((t) => `.${t}{color:${d[t]}!important}.fill-${t}{background:${d[t]}!important}`),
    ...series.dark.map((c, i) => `.fill-s${i}{background:${c}!important}`),
  ];
  return `body{margin:0}h1,p{margin:0}.num{font-variant-numeric:tabular-nums}@media (prefers-color-scheme:dark){${rules.join("")}}`;
}

function block(b: Block): string {
  const top = `margin-top:28px`;
  switch (b.type) {
    case "text":
      return `<p class="ink1" style="${top};font-size:15px;line-height:23px;color:${light.ink1}">${lines(b.text)}</p>`;
    case "figures": {
      const width = Math.floor(100 / b.figures.length);
      const cells = b.figures.map((f) => `<td valign="top" width="${width}%" style="padding-right:12px">
<p class="ink2" style="font-size:12px;line-height:16px;color:${light.ink2}">${esc(f.label)}</p>
<p class="num ${f.change ? "ink" : (f.tone ?? "ink")}" style="margin-top:4px;font-size:20px;line-height:26px;font-weight:500;color:${f.change ? light.ink : ink(f.tone, light.ink)}">${esc(f.value)}</p>
${f.change ? `<p class="num ${f.tone ?? "ink2"}" style="margin-top:2px;font-size:13px;line-height:18px;color:${ink(f.tone, light.ink2)}">${esc(f.change)}</p>` : ""}</td>`);
      return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="${top}"><tr>${cells.join("")}</tr></table>`;
    }
    case "split": {
      const rest = Math.max(0, 1 - sum(b.parts));
      const fills = b.parts.map(fill);
      const bar = b.parts
        .flatMap((p, i) => (p.weight > 0 ? [`<td class="${fills[i].cls}" width="${pct(p.weight)}" style="height:8px;font-size:0;line-height:0;background:${fills[i].color}">&nbsp;</td>`] : []))
        .join(`<td width="2" style="font-size:0;line-height:0">&nbsp;</td>`);
      const blank = rest > 0.0001 ? `<td width="2" style="font-size:0">&nbsp;</td><td class="blank" width="${pct(rest)}" style="height:8px;font-size:0;line-height:0;background:${light.blank}">&nbsp;</td>` : "";
      const legend = b.parts
        .map((p, i) => `<td style="padding:10px 16px 0 0;white-space:nowrap"><span class="${fills[i].cls}" style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${fills[i].color};vertical-align:middle"></span>
<span class="ink1" style="font-size:13px;color:${light.ink1};vertical-align:middle;padding-left:6px">${esc(p.label)}</span>
<span class="num ink2" style="font-size:13px;color:${light.ink2};vertical-align:middle;padding-left:4px">${percent(p.weight)}</span></td>`)
        .join("");
      return `<div style="${top}">${label(b.label)}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="border-radius:3px;overflow:hidden"><tr>${bar}${blank}</tr></table>
<table role="presentation" cellpadding="0" cellspacing="0"><tr>${legend}</tr></table></div>`;
    }
    case "rows": {
      const rows = b.rows.map((r, i) => `<tr><td class="rule" style="padding:10px 12px 10px 0;${i ? `border-top:1px solid ${light.line};` : ""}vertical-align:top">
<p class="ink" style="font-size:14px;line-height:20px;color:${light.ink}">${esc(r.label)}</p>
${r.note ? `<p class="ink2" style="margin-top:2px;font-size:12px;line-height:17px;color:${light.ink2}">${esc(r.note)}</p>` : ""}</td>
<td align="right" class="rule" style="padding:10px 0;${i ? `border-top:1px solid ${light.line};` : ""}vertical-align:top;white-space:nowrap">
${r.value ? `<p class="num ${r.tone ?? "ink"}" style="font-size:14px;line-height:20px;color:${ink(r.tone, light.ink)}">${esc(r.value)}</p>` : ""}</td></tr>`);
      return `<div style="${top}">${label(b.label)}<table role="presentation" width="100%" cellpadding="0" cellspacing="0">${rows.join("")}</table></div>`;
    }
    case "timeline": {
      const items = b.items.map((e, i) => `<tr><td class="rule num ink2" width="72" style="padding:10px 12px 10px 0;${i ? `border-top:1px solid ${light.line};` : ""}vertical-align:top;white-space:nowrap;font-size:13px;line-height:20px;color:${light.ink2}">${esc(e.at)}</td>
<td class="rule" style="padding:10px 0;${i ? `border-top:1px solid ${light.line};` : ""}vertical-align:top">
<p class="${e.tone ?? "ink"}" style="font-size:14px;line-height:20px;color:${ink(e.tone, light.ink)}">${esc(e.label)}</p>
${e.note ? `<p class="ink2" style="margin-top:2px;font-size:12px;line-height:17px;color:${light.ink2}">${esc(e.note)}</p>` : ""}</td></tr>`);
      return `<div style="${top}">${label(b.label)}<table role="presentation" width="100%" cellpadding="0" cellspacing="0">${items.join("")}</table></div>`;
    }
    case "compare": {
      const cell = (text: string, cls: string, color: string, first: boolean) =>
        `<td align="right" class="rule num ${cls}" style="padding:10px 0 10px 16px;${first ? "" : `border-top:1px solid ${light.line};`}white-space:nowrap;font-size:14px;line-height:20px;color:${color}">${esc(text)}</td>`;
      const head = `<tr><td></td>${b.columns.map((c) => `<td align="right" class="ink2" style="padding:0 0 6px 16px;font-size:12px;line-height:16px;color:${light.ink2}">${esc(c)}</td>`).join("")}</tr>`;
      const rows = b.rows.map((r, i) => `<tr><td class="rule ink" style="padding:10px 12px 10px 0;${i ? `border-top:1px solid ${light.line};` : ""}font-size:14px;line-height:20px;color:${light.ink}">${esc(r.label)}</td>${r.values.map((v) => cell(v, r.tone ?? "ink", ink(r.tone, light.ink), i === 0)).join("")}</tr>`);
      return `<div style="${top}">${label(b.label)}<table role="presentation" width="100%" cellpadding="0" cellspacing="0">${head}${rows.join("")}</table></div>`;
    }
    case "chart":
      return `<div style="${top}">${label(b.label)}<p class="num ${b.tone ?? "ink"}" style="font-size:15px;line-height:23px;color:${ink(b.tone, light.ink)}">${esc(chartLine(b))}</p></div>`;
  }
}

// chartLine is a chart as text: its first and last values, and the span.
function chartLine(b: Extract<Block, { type: "chart" }>): string {
  const span = b.from || b.to ? `  ${[b.from, b.to].filter(Boolean).join(" to ")}` : "";
  return `${b.points[0]} to ${b.points[b.points.length - 1]}${span}`;
}

function label(text?: string): string {
  return text ? `<p class="ink2" style="margin-bottom:8px;font-size:12px;line-height:16px;color:${light.ink2}">${esc(text)}</p>` : "";
}

// fill is a part's colour: its tone, else the next series pigment.
function fill(p: Part, i: number): { cls: string; color: string } {
  if (p.tone) return { cls: `fill-${p.tone}`, color: light[p.tone] };
  const s = i % series.light.length;
  return { cls: `fill-s${s}`, color: series.light[s] };
}

function ink(tone: Tone | undefined, plain: string): string {
  return tone ? light[tone] : plain;
}

function text(n: Notice): string {
  const out = [n.title, "", n.body];
  for (const b of n.blocks ?? []) {
    out.push("");
    switch (b.type) {
      case "text":
        out.push(b.text);
        break;
      case "figures":
        for (const f of b.figures) out.push([f.label, f.value, f.change].filter(Boolean).join("  "));
        break;
      case "split":
        if (b.label) out.push(b.label);
        out.push(b.parts.map((p) => `${p.label} ${percent(p.weight)}`).join("  "));
        break;
      case "rows":
        if (b.label) out.push(b.label);
        for (const r of b.rows) out.push([r.label, r.value, r.note].filter(Boolean).join("  "));
        break;
      case "timeline":
        if (b.label) out.push(b.label);
        for (const e of b.items) out.push([e.at, e.label, e.note].filter(Boolean).join("  "));
        break;
      case "compare":
        if (b.label) out.push(b.label);
        out.push(b.columns.join("  "));
        for (const r of b.rows) out.push([r.label, ...r.values].join("  "));
        break;
      case "chart":
        out.push([b.label, chartLine(b)].filter(Boolean).join("  "));
        break;
    }
  }
  if (n.link) out.push("", `${n.link.label}: ${n.link.url}`);
  out.push("", "Your glud agent. Notices: https://glud.app/settings");
  return out.join("\n").replace(/\n{3,}/g, "\n\n").trim() + "\n";
}

function sum(parts: Part[]): number {
  return parts.reduce((s, p) => s + p.weight, 0);
}

function pct(w: number): string {
  return `${(w * 100).toFixed(2)}%`;
}

function percent(w: number): string {
  return `${Math.round(w * 100)}%`;
}

function lines(s: string): string {
  return esc(s).replace(/\n/g, "<br>");
}

function esc(s: string): string {
  return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}
