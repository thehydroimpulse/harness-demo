// recall-recent is a recall program to race the default: it ranks notes by
// how well they match the question and by how new they are, fused by
// reciprocal rank, so a newer note on the same subject comes before an older
// one that matches as well.

import { record, type HarnessRecord } from "@harness/sdk";

interface RecallInput {
  question: string;
}

// The most notes recall returns.
const LIMIT = 50;
// How much a rank near the top counts more than one further down, as
// reciprocal rank fusion usually sets it.
const K = 60;

export default function recallRecent(input: RecallInput): HarnessRecord[] {
  const notes = record.search({ kind: "note" });
  const matched = record.search({ kind: "note", search: input.question });
  const score = new Map<string, number>();
  matched.forEach((n, i) => score.set(n.id, 1 / (K + i + 1)));
  const newest = [...notes].sort((a, b) => (a.at < b.at ? 1 : a.at > b.at ? -1 : 0));
  newest.forEach((n, i) => score.set(n.id, (score.get(n.id) ?? 0) + 1 / (K + i + 1)));
  const ranked = [...notes].sort((a, b) => (score.get(b.id) ?? 0) - (score.get(a.id) ?? 0) || (a.id < b.id ? -1 : 1));
  return ranked.slice(0, LIMIT);
}
