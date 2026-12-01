// Consolidate turns episodes into notes. An episode is what one run did (see
// goal.ts). A note is what stays true, and is what recall returns to later
// runs. It runs as the wake of a goal that keeps memory, such as one woken
// each night. The RLM loop reads the episodes kept since the last
// consolidation and the notes so far, and writes the notes that change, each
// with a ref to the episodes it came from. It also reads the proposals a
// person settled or replied on since: what was proposed, the person's edits,
// their choice and the thread, which hold what they prefer. The record
// consolidation/<goal> then marks how far it got.

import { record, harness, type Batch, type HarnessRecord } from "@harness/sdk";

interface Wake extends Batch {
  model?: string;
  maxTokens?: number;
}

interface Goal {
  charter: string;
  grant: number;
}

// Consolidation is the body of consolidation/<goal>: the time of the last
// episode it read.
interface Consolidation {
  through: string;
}

const QUESTION = `Consolidate memory. input.episodes are what earlier runs did, oldest first, and input.notes are the notes kept so far. Notes are the only memory a later run gets: episodes are not recalled.

Keep what stays true and a later run needs: a fact, a preference, an instruction or a correction. Keep one note per subject. When an episode changes what a note holds, write that note's id again with the new value, so no note keeps a value that is no longer true. Ref each note you write to the episodes it came from: host.commit({ writes: [{ id, kind: "note", body }], refs: [{ from: id, to: { id: episode id, version }, label: "from" }] }). Leave out what will not matter later.

Answer with the ids of the notes you wrote, or none.`;

// PROPOSALS joins QUESTION only when a proposal changed, so a night without
// one sends the same prompt as before.
const PROPOSALS = `

input.proposals are the agent's proposals that the person settled or replied on since, oldest first: what the agent proposed in writes, its reason, the status the person chose, edits holding the person's own version of a record in place of the proposed one, and replies holding the thread. Each says what the person wants that the agent got wrong or right: what they changed in its words or numbers, what they declined and why, what they asked in the thread. Keep each lasting preference as a note, such as "Daniel keeps a fund on the watch list until it has been out of every symphony for a month", and ref it to the proposal: { from: id, to: { id: proposal id, version }, label: "from" }. Leave out a one-off choice.`;

export default function consolidate(wake: Wake): { answer: string; episodes: number } {
  if (!wake.goal) throw new Error("consolidate runs as a goal's wake");
  const kept = record.get(wake.goal.id);
  if (!kept) throw new Error(`no goal ${wake.goal.id}`);
  const g = kept.body as Goal;
  const mark = `consolidation/${wake.goal.id.replace(/^goal\//, "")}`;
  const through = (record.get(mark)?.body as Consolidation | undefined)?.through ?? "";
  const episodes = record
    .search({ kind: "episode" })
    .filter((e) => e.at > through)
    .sort((a, b) => (a.at < b.at ? -1 : a.at > b.at ? 1 : a.id < b.id ? -1 : 1));
  const proposals = record
    .search({ kind: "proposal" })
    .filter((p) => p.at > through && isSettledOrReplied(p.body as Proposal))
    .sort((a, b) => (a.at < b.at ? -1 : a.at > b.at ? 1 : a.id < b.id ? -1 : 1));
  if (episodes.length === 0 && proposals.length === 0) return { answer: "none", episodes: 0 };
  const context: Record<string, unknown> = { episodes: episodes.map(brief), notes: record.search({ kind: "note" }).map(brief) };
  if (proposals.length > 0) context.proposals = proposals.map(outcome);
  const reply = harness.rlmQuery({
    head: [{ role: "user", text: `You keep the goal ${kept.id}: ${g.charter}` }],
    question: proposals.length > 0 ? QUESTION + PROPOSALS : QUESTION,
    context,
    model: wake.model,
    maxTokens: wake.maxTokens,
    grant: g.grant,
  });
  const read = [...episodes, ...proposals];
  record.commit({
    writes: [{ id: mark, kind: "consolidation", body: { through: read.map((r) => r.at).reduce((a, b) => (a > b ? a : b)) } }],
    refs: read.map((r) => ({ from: mark, to: { id: r.id, version: r.version }, label: "read" })),
  });
  return { answer: reply.answer, episodes: episodes.length };
}

// Proposal is a proposal record's body, as harness.Proposal writes it.
interface Proposal {
  transition: { writes?: { id: string; kind: string; body: unknown }[] };
  reason: string;
  status: "open" | "accepted" | "rejected";
  edits?: Record<string, unknown>;
  replies?: { by: string; text: string; at: string }[];
}

// isSettledOrReplied returns whether a person settled p or wrote on its
// thread.
function isSettledOrReplied(p: Proposal): boolean {
  return p.status !== "open" || (p.replies?.length ?? 0) > 0;
}

// outcome is what the loop needs of a proposal record.
function outcome(r: HarnessRecord) {
  const p = r.body as Proposal;
  return { id: r.id, version: r.version, at: r.at, status: p.status, reason: p.reason, writes: p.transition.writes ?? [], edits: p.edits ?? {}, replies: p.replies ?? [] };
}

// brief is what the loop needs of a record.
function brief(r: HarnessRecord) {
  return { id: r.id, version: r.version, at: r.at, body: r.body };
}
