// A cell runs code a model wrote, as a child scope of its own: the body of
// an async function of input, host, submit, recall and market, whose return
// value is what the model sees next. The code is in the input, so a rerun runs the
// same code. submit(answer) ends the loop with that answer once the cell is
// done. recall(question) runs a recall program as a child scope and returns
// what it found: the task's, else the one the record "recall" names, else
// recall.ts. Writing that record changes how every later loop recalls, with
// no deploy. market calls the host's tools through typed functions, the
// only way a cell reaches them: the host it hands the code has no tool.

import { market, type Market } from "@harness/market";
import { program, record, type Host, type Program } from "@harness/sdk";

interface CellInput {
  code: string;
  input: unknown;
  recall?: Program;
}

const RECALL = { name: "recall", version: "v1" };

interface CellResult {
  value: unknown;
  // The answer the code submitted, if it did.
  submitted?: string;
}

const AsyncFunction = (async () => {}).constructor as new (
  ...args: string[]
) => (
  input: unknown,
  host: Omit<Host, "tool">,
  submit: (answer: unknown) => void,
  recall: (question: string) => unknown,
  market: Market,
) => Promise<unknown>;

// The engine passes host as the second argument. The cell hands it to the
// code without tool, which uses it as the prompt describes.
export default async function main(cell: CellInput, host: Host): Promise<CellResult> {
  let submitted: string | undefined;
  const submit = (answer: unknown) => {
    submitted = typeof answer === "string" ? answer : JSON.stringify(answer);
  };
  const recall = (question: string) => program.call(cell.recall ?? chosen(), { question });
  const { tool: _tool, ...records } = host;
  const run = new AsyncFunction("input", "host", "submit", "recall", "market", cell.code);
  const value = (await run(cell.input, records, submit, recall, market)) ?? null;
  return submitted === undefined ? { value } : { value, submitted };
}

// chosen is the recall program the record "recall" names, or recall.ts.
function chosen(): Program {
  const p = record.search({ id: "recall", kind: "recall" })[0]?.body as { name?: unknown; version?: unknown } | undefined;
  return typeof p?.name === "string" && typeof p?.version === "string" ? { name: p.name, version: p.version } : RECALL;
}
