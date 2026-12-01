// llm sends the model one question and returns its text: harness.llmQuery.

import { MODEL, harness, type LLMQuery } from "@harness/sdk";

export default function llm(q: Omit<LLMQuery, "grant">): string {
  const reply = harness.dialog({
    model: q.model ?? MODEL,
    system: q.system ?? "",
    messages: [{ role: "user", text: q.prompt }],
    maxTokens: q.maxTokens ?? 4000,
  });
  if (reply.stop !== "end") throw new Error(`the model stopped with ${reply.stop}`);
  return reply.text.trim();
}
