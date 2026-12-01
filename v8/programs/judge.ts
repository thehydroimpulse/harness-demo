// judge picks one of a few options and gives the reason in a line: harness.judge. The
// model replies by calling decide, whose input allows only the options, so
// the pick is always one of them. A reply that does not call it gets one more
// turn to.

import { MODEL, harness, type JudgeQuery, type Judgment, type Message, type ModelFunction } from "@harness/sdk";

const SYSTEM = `You decide between a few options for an agent that watches markets for one person. Read the question and the context, then call decide once with the option that fits and why, in one short line of plain words.`;

const TRIES = 2;

export default function judge(q: Omit<JudgeQuery<string>, "grant">): Judgment<string> {
  const decide: ModelFunction = {
    name: "decide",
    description: "Picks one option and says why.",
    input: {
      type: "object",
      properties: { pick: { type: "string", enum: [...q.options] }, why: { type: "string" } },
      required: ["pick", "why"],
      additionalProperties: false,
    },
  };
  const context = q.context === undefined ? "" : `\n\nContext:\n${JSON.stringify(q.context)}`;
  const messages: Message[] = [{ role: "user", text: `${q.question}\n\nOptions: ${q.options.join(", ")}${context}` }];
  for (let turn = 1; turn <= TRIES; turn++) {
    const reply = harness.dialog({ model: q.model ?? MODEL, system: SYSTEM, functions: [decide], messages, maxTokens: 1000 });
    if (reply.stop !== "end") throw new Error(`the model stopped with ${reply.stop}`);
    messages.push(reply.message);
    const calls = reply.calls ?? [];
    const [call] = calls;
    const input = (call?.input ?? {}) as { pick?: unknown; why?: unknown };
    if (call?.name === decide.name && typeof input.pick === "string" && q.options.includes(input.pick)) {
      return { pick: input.pick, why: typeof input.why === "string" ? input.why : "" };
    }
    const output = `Call decide once, with pick one of ${q.options.join(", ")}.`;
    if (calls.length > 0) messages.push({ role: "user", results: calls.map((c) => ({ call: c.id, output, failed: true })) });
    else messages.push({ role: "user", text: "Call decide with your pick." });
  }
  throw new Error(`no pick after ${TRIES} turns`);
}
