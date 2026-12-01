// A probe: an agent's pass over a span of a page a person is writing. The
// page's editor opens one when the person writes something worth checking,
// such as a claim with a number, or picks Investigate on a selection. The
// RLM loop works it out with code against glud's tools, and the probe keeps
// what it found on the probe record: a finding in a line, a note, the span
// rewritten when it is off, blocks of figures to set under the paragraph, a
// view, and a sub-page. The editor shows each as it lands, and the person
// accepts or declines what changes their words.

import { record, harness, type RLMAnswer } from "@harness/sdk";

// The work the editor requests. check: is the claim right. investigate: what
// bears on it. calculate: work the number out. backtest: trade the idea over
// past sessions. view: draw it as a live view.
type Intent = "check" | "investigate" | "calculate" | "backtest" | "view";

interface ProbeInput {
  probe: string;
  intent: Intent;
  text: string;
  paragraph: string;
  page: { name: string; title: string; text: string };
  person: string;
  tools: string;
  // @harness/view's declarations, for a view.
  views: string;
  model?: string;
  grant: number;
}

// Result is what the probe keeps when it is done. pages.Result in Go reads it.
interface Result {
  title: string;
  note: string;
  verdict?: "holds" | "off" | "unclear";
  rewrite?: string;
  blocks?: unknown[];
  view?: string;
  page?: { name?: string; title: string; text: string };
}

const HEAD = `You work beside a person writing a page about their market strategy in glud. They write in plain prose. You read what they wrote, work it out with code against glud's tools, and return what makes the page better: a finding, the numbers behind it, or the span rewritten when it is wrong. You never trade and never chat.

State only what a value you read shows, and say "unclear" when no value does. A symphony trades only at the close: in market.day(), held is what it holds now, since the last close, and holds is what it would switch to if it decided at this read. So a symphony whose holds differs from its held is about to flip, and has not flipped yet. Notes from recall are what earlier runs believed, and some were wrong: read every holding, price and level from a tool now, never from a note.

Write as the page does: plain words, New York Times style, no hedges, no filler, and no account of what you ran. Name each fund by its ticker and each symphony by its name.

Submit one JSON object, from a cell with submit(object):
- "title": the finding in at most 60 characters, such as "QQQ sits 2.4 percent below its 200-day line".
- "note": one or two sentences that back it. Write each thing a point rests on as a link the person can open: a fund as [QQQ](fund:QQQ), its chart as [QQQ and its line](graph:QQQ), a symphony as [KMLM](symphony:kmlm), a trading day as [Dec. 1](session:2026-12-01). Every link has words in brackets.
- "verdict": for a check only. "holds" when the span is right, "off" when it is wrong, "unclear" when the data cannot say.
- "rewrite": only when the span is off, or when the page asked for a figure the span lacks: the span's words corrected, in the person's voice, about as long, with no markup.
- "blocks": up to two blocks of the numbers behind the finding, set under the paragraph. A block is { "type": "figures", "figures": [up to 4 { "label", "value", "change", "tone" }] }, { "type": "rows", "label", "rows": [{ "label", "value", "note", "tone" }] } or { "type": "split", "label", "parts": [{ "label", "weight": a fraction }] }. Values are text as they should read, such as "667.31" or "-2.4%". A tone is "up", "down" or "signal", and most values have none. Leave blocks out when the title says it all.
- "view": only when asked for a view: one TSX module as described below.
- "page": only when what you found is too long for a note: { "title", "text": paragraphs separated by blank lines }, kept as a page of its own and linked from this one.

Leave out every field you do not fill.`;

const QUESTIONS: Record<Intent, string> = {
  check: "Check the span against glud's data now. If a number or a claim in it is off, give the right one as the rewrite.",
  investigate: "Investigate the span: find what in glud's data bears on it now and what it means for the person's strategy.",
  calculate: "Work out what the span asks for with code: read the data the calculation needs and compute it. Give the result as the title and figures.",
  backtest: "Turn the span into a backtest with market.backtest: a symphony by name, or a system's TypeScript when the span describes rules of its own. Compare it with holding QQQ over the same sessions, and give the yearly rate, the worst drop and the comparison as figures.",
  view: "Draw what the span describes as a live view that reads glud's tools as the viewer, so it stays current.",
};

const VIEW = `A view is one TSX module whose default export is a React component with no props. It imports only from "react" and "@harness/view", and has no network: it reads glud's tools as the viewer with useTool(name, input). A tool's name is its path under market, such as "trend". Draw only with the parts @harness/view declares: no HTML elements, no styles, no colors, few words.

@harness/view:
`;

export default function probe(input: ProbeInput): RLMAnswer {
  const kept = record.get(input.probe);
  if (!kept) throw new Error(`no probe ${input.probe}`);
  const head = input.intent === "view" ? `${HEAD}\n\n${VIEW}${input.views}` : HEAD;
  const reply = harness.rlmQuery({
    head: [{ role: "user", text: head }],
    question: `${QUESTIONS[input.intent]}\n\nThe span: "${input.text}"\n\nThe span's paragraph, the page's title and its text are in input.`,
    context: { span: input.text, paragraph: input.paragraph, page: input.page, person: input.person },
    tools: input.tools,
    model: input.model,
    maxTurns: 8,
    grant: input.grant,
  });
  const result = parse(reply.answer);
  const body = kept.body as Record<string, unknown>;
  const writes = [];
  if (result?.page) {
    // A sub-page is a page of the person's own, written by the agent, that
    // the probe's page links to.
    result.page.name = `${input.page.name}-${slug(result.page.title)}`;
    writes.push({ id: `page/${input.person}/${result.page.name}`, kind: "page", body: { title: result.page.title, text: result.page.text, parent: input.page.name } });
  }
  writes.push({ id: input.probe, kind: "probe", body: { ...body, status: result ? "done" : "failed", result, reason: result ? undefined : "the answer was not a result" } });
  record.commit({ writes, reads: [{ id: kept.id, version: kept.version }] });
  return reply;
}

// parse returns the result the answer holds, or undefined when it holds none.
function parse(answer: string): Result | undefined {
  const start = answer.indexOf("{");
  const end = answer.lastIndexOf("}");
  if (start < 0 || end < start) return undefined;
  try {
    const r = JSON.parse(answer.slice(start, end + 1)) as Result;
    return typeof r.title === "string" ? r : undefined;
  } catch {
    return undefined;
  }
}

// slug is a title as a page name: lowercase words joined by dashes.
function slug(title: string): string {
  return title.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 40) || "notes";
}
