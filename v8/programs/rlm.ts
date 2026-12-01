// The RLM loop: the model works out an answer by writing code cells. Each cell
// runs as a child scope (cell.ts) with the task's context as its input, and
// what it returns comes back as the next message, until the model gives its answer.
// What the model keeps for later conversations it keeps as note records,
// which outlast the loop.

import {
  MODEL,
  program,
  harness,
  type Call,
  type HostError,
  type Message,
  type ModelFunction,
  type Result,
  type RLMAnswer,
  type RLMQuery,
} from "@harness/sdk";

type Task = Omit<RLMQuery, "grant">;

// RUN is the one function the model calls: it writes code, never a raw tool
// call.
const RUN: ModelFunction = {
  name: "run",
  description: "Runs a JavaScript cell and returns what the cell returned, as JSON.",
  input: {
    type: "object",
    properties: { code: { type: "string", description: "The body of an async function of (input, host, submit, recall, market)." } },
    required: ["code"],
    additionalProperties: false,
  },
};

const CELL = { name: "cell", version: "v1" };
// The most of a cell's result the model sees, in characters.
const LIMIT = 4000;

const SYSTEM = `You answer a question by running JavaScript cells with the run function.

A cell is the body of an async function of (input, host, submit, recall, market). input is the task's context, described under the question. Return what you want to see next; it comes back as JSON, cut to ${LIMIT} characters. Read only what you need: filter and count in code rather than returning whole datasets.

When a cell has the answer, call submit(answer) in it: the conversation ends with that answer once the cell is done, without another turn. Submit exactly what the question asks for, in the form it asks, with nothing around it. When you know the answer without running code, reply with it: a reply without a call is taken as the answer word for word, so write the answer alone, in the same form, with no working or explanation.

market calls the tools the conversation lists, such as market.trend({ ticker: "QQQ" }), and returns the tool's output. A tool that fails throws an error with failed set. Date.now, new Date() and Math.random throw; use host.now() for the time.

Notes are your memory. They last after this conversation; nothing else does. A later conversation starts empty and knows only what was kept. Keep what should be remembered as a note: host.commit({ writes: [{ id, kind: "note", body }] }). Writing an id again replaces that note, so give each subject one id and write it again when it changes.

recall(question) returns the notes that may bear on a question, best match first. An earlier conversation may have kept an instruction, a preference, a correction or a fact that changes the answer, and nothing here shows it to you unless you look. So before you answer, call recall in the same cell that does the work, unless the question gives you everything. A note's instruction holds until the question overrides it.

host.query(q) reads records directly, the latest version of each: q can set id, kind, prefix (ids that start with it), where (a JSON object each body contains), search (any of its words, best match first) and limit. host.query({ kind: "note" }) lists every note.

Do the work in as few cells as you can: one cell can look at the data and compute the answer at once.`;

export default function rlm(task: Task): RLMAnswer {
  const maxTurns = task.maxTurns ?? 12;
  // The conversation only grows, so each prompt reads the one before it from
  // the cache, and the model keeps its reasoning from turn to turn.
  // A head opens every conversation the same way, so the next one reads it
  // from the cache too.
  const messages: Message[] = [...(task.history ?? task.head ?? []), { role: "user", text: question(task) }];
  let cost = 0;
  for (let turn = 1; turn <= maxTurns; turn++) {
    const reply = harness.dialog({
      model: task.model ?? MODEL,
      system: SYSTEM,
      functions: [RUN],
      messages,
      head: task.head?.length,
      maxTokens: task.maxTokens ?? 32000,
    });
    cost += reply.cost;
    messages.push(reply.message);
    if (reply.stop !== "end") {
      throw new Error(`turn ${turn}: the model stopped with ${reply.stop}`);
    }
    const calls = reply.calls ?? [];
    if (calls.length === 0) {
      return { answer: reply.text.trim(), turns: turn, cost, messages };
    }
    const results: Result[] = [];
    let submitted: string | undefined;
    for (const call of calls) {
      if (submitted !== undefined) {
        results.push({ call: call.id, output: "Not run: a cell before it submitted the answer.", failed: true });
        continue;
      }
      const seen = observe(task, call);
      results.push({ call: call.id, output: seen.text, failed: seen.failed });
      submitted = seen.submitted;
    }
    // Every call gets its result, even after a submit, so a later
    // conversation can go on from these messages.
    messages.push({ role: "user", results });
    if (submitted !== undefined) {
      return { answer: submitted, turns: turn, cost, messages };
    }
    messages.push({ role: "system", text: next(turn + 1, maxTurns) });
  }
  throw new Error(`no answer after ${maxTurns} turns`);
}

// next is the instruction for the coming turn. It goes after the results as
// a system message, which leaves the turns before it as they were.
function next(turn: number, maxTurns: number): string {
  if (turn === maxTurns) {
    return `This is the last turn of ${maxTurns}. Answer now: submit the answer from a cell, or reply with it.`;
  }
  return `Turn ${turn} of ${maxTurns}. If what you have answers the question, answer now.`;
}

function question(task: Task): string {
  const tools = task.tools ? `\n\nThe tools on market:\n${task.tools}` : "";
  return `${task.question}\n\ninput is ${shape(task.context ?? null, 0)}.${tools}`;
}

// shape describes a value in a few lines, so the first cell need not look at
// the data before it can use it.
function shape(value: unknown, depth: number): string {
  if (value === null) return "null";
  if (Array.isArray(value)) {
    if (value.length === 0) return "an empty array";
    return `an array of ${value.length} items, the first ${clip(JSON.stringify(value[0]), 300)}`;
  }
  if (typeof value === "object") {
    const keys = Object.keys(value);
    if (keys.length === 0) return "an empty object";
    if (depth > 0) return `an object with keys ${keys.slice(0, 20).join(", ")}`;
    const lines = keys.slice(0, 12).map((k) => `\n- ${k}: ${shape((value as Record<string, unknown>)[k], depth + 1)}`);
    const more = keys.length > 12 ? `\n- and ${keys.length - 12} more keys` : "";
    return `an object:${lines.join("")}${more}`;
  }
  if (typeof value === "string") return `a string of ${value.length} characters: ${clip(JSON.stringify(value), 200)}`;
  return JSON.stringify(value);
}

function clip(text: string, limit: number): string {
  return text.length > limit ? `${text.slice(0, limit)}…` : text;
}

interface CellResult {
  value: unknown;
  submitted?: string;
}

// observe runs a call's code in a cell and returns what the model sees of
// it, or the answer the cell submitted.
function observe(task: Task, call: Call): { text: string; failed?: boolean; submitted?: string } {
  const code = (call.input as { code?: unknown }).code;
  if (call.name !== RUN.name || typeof code !== "string") {
    return { text: `There is no function ${call.name} with that input; call run with { code }.`, failed: true };
  }
  try {
    const result = program.call<CellResult>(CELL, { code, input: task.context ?? null, recall: task.recall }, { grant: task.cellGrant ?? 0 });
    const text = JSON.stringify(result.value) ?? "null";
    return {
      text: text.length > LIMIT ? `${text.slice(0, LIMIT)}… (${text.length} characters in all)` : text,
      submitted: result.submitted,
    };
  } catch (err) {
    if (!(err as HostError).failed) throw err;
    return { text: `The cell failed: ${(err as HostError).message}`, failed: true };
  }
}
