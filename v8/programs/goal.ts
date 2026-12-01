// A goal's wake: the RLM loop on what woke the goal. The goal's charter opens
// the conversation as its head, the same on every wake, so each wake reads it
// from the cache. The events go to the loop by id and version, and a cell
// reads what it needs. The wake ends by keeping an episode: what woke it and
// what the loop answered, which consolidate.ts later turns into notes.

import { record, harness, scope, type Batch, type RLMAnswer } from "@harness/sdk";

interface Wake extends Batch {
  model?: string;
  maxTokens?: number;
}

// The goal record's body, as harness.Goal writes it.
interface Goal {
  charter: string;
  tools?: string;
  grant: number;
}

export default function goal(wake: Wake): RLMAnswer {
  if (!wake.goal) throw new Error("a goal's wake needs the goal it serves");
  const kept = record.get(wake.goal.id);
  if (!kept) throw new Error(`no goal ${wake.goal.id}`);
  const g = kept.body as Goal;
  const events = wake.events.map((e) => ({ id: e.id, version: e.version, kind: e.kind }));
  const woke = events.map((e) => `${e.id}@${e.version} (${e.kind})`).join(", ");
  const tools = g.tools ? `\n\nThe tools on market:\n${g.tools}` : "";
  const reply = harness.rlmQuery({
    head: [{ role: "user", text: `You keep the goal ${kept.id}: ${g.charter}${tools}` }],
    question: `The wake ${wake.sub} saw ${woke}. Read what you need, act on the goal, and answer with what you did.`,
    context: { goal: wake.goal, events },
    model: wake.model,
    maxTokens: wake.maxTokens,
    grant: g.grant,
  });
  // The run is goal/<name>/<wake>/<event>, so the episode is
  // episode/<name>/<wake>/<event>.
  const id = `episode/${scope.id.replace(/^goal\//, "")}`;
  record.commit({
    writes: [{ id, kind: "episode", body: { goal: wake.goal, wake: wake.sub, events: woke, answer: reply.answer } }],
    refs: [{ from: id, to: wake.goal, label: "serves" }],
  });
  return reply;
}
