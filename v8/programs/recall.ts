// recall is what a cell's recall(question) runs: it returns the notes that
// may bear on a question. A task can name another program in its place, so
// how the model remembers can be rewritten and measured on its own. This one
// returns the notes that share words with the question, best match first,
// then the rest.

import { record, type HarnessRecord } from "@harness/sdk";

interface RecallInput {
  question: string;
}

// The most notes recall returns.
const LIMIT = 50;

export default function recall(input: RecallInput): HarnessRecord[] {
  const matched = record.search({ kind: "note", search: input.question, limit: LIMIT });
  const seen = new Set(matched.map((n) => n.id));
  const rest = record.search({ kind: "note", limit: LIMIT }).filter((n) => !seen.has(n.id));
  return [...matched, ...rest].slice(0, LIMIT);
}
