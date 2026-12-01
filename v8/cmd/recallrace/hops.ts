// hops is a recall program that reads in two steps: it searches the notes
// for the question, then searches again for the words with a digit in them,
// such as ids, that its best notes have. A note that names something only by
// id is then found from one that states what it is.

interface RecallInput {
  question: string;
}

// The most notes recall returns, and the notes whose ids it follows.
const LIMIT = 50;
const FOLLOW = 3;

export function main(input: RecallInput, host: Host): HarnessRecord[] {
  const first = host.query({ kind: "note", search: input.question, limit: LIMIT });
  const ids = new Set<string>();
  for (const n of first.slice(0, FOLLOW)) {
    for (const id of `${n.id} ${JSON.stringify(n.body)}`.match(/[\p{L}\p{N}_-]*\p{N}[\p{L}\p{N}_-]*/gu) ?? []) ids.add(id);
  }
  const second = ids.size ? host.query({ kind: "note", search: [...ids].join(" "), limit: LIMIT }) : [];
  const seen = new Set<string>();
  const out: HarnessRecord[] = [];
  // Notes found by following an id come first: they hold what the first
  // notes only point to.
  for (const n of [...second.filter((n) => !first.slice(0, FOLLOW).some((f) => f.id === n.id)), ...first]) {
    if (!seen.has(n.id)) {
      seen.add(n.id);
      out.push(n);
    }
  }
  return out.slice(0, LIMIT);
}
