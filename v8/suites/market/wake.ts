// A case of the market suite: one wake of a person's market goal, run again
// with goal, then the judge reads what the wake wrote for the person against
// the writing rules of the goal's charter: its answer, its take's headline
// and note, and its notices.

import { program, record, harness, type Batch, type Judgment, type RLMAnswer } from "@harness/sdk";

interface Wake extends Batch {
  model?: string;
}

// The goal record's body, as harness.Goal writes it.
interface Goal {
  charter: string;
  grant: number;
}

// GOAL is the program of a goal's wake.
const GOAL = { name: "goal", version: "v1" };

// JUDGE_GRANT is what the judge may spend, in micro-USD.
const JUDGE_GRANT = 200_000;

const QUESTION = `Does the agent's writing follow the writing rules of its charter? Pick "breaks" when any piece says a fact twice in other words, describes what the agent read, ran, saved or checked, explains why something did not happen, hedges, adds filler or reassurance, or names one thing two ways. Otherwise pick "follows". When it breaks one, give the first rule it breaks and quote the words.`;

export default function wake(input: Wake): { answer: string; writing: Judgment<"follows" | "breaks"> } {
  if (!input.goal) throw new Error("a market case needs the goal it serves");
  const goal = record.get(input.goal.id)?.body as Goal | undefined;
  if (!goal) throw new Error(`no goal ${input.goal.id}`);
  const reply = program.call<RLMAnswer>(GOAL, input, { grant: goal.grant });
  // Records the case starts with have no scope. The wake wrote the rest.
  const written = (kind: string) =>
    record.search({ kind }).filter((r) => r.scope !== "").map((r) => r.body as Record<string, unknown>);
  const takes = written("day").map((t) => ({ headline: t.headline, note: t.note }));
  const notices = written("notice").map((n) => ({ title: n.title, body: n.body }));
  const writing = harness.judge({
    question: QUESTION,
    options: ["follows", "breaks"] as const,
    context: { charter: goal.charter, answer: reply.answer, takes, notices },
    model: input.model,
    grant: JUDGE_GRANT,
  });
  return { answer: reply.answer, writing };
}
