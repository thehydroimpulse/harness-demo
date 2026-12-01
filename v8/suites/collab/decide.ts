// A decision on records a person also edits. The RLM loop reads the records
// the question names and commits what it decides. A person may change a
// record while the loop works, and owns the kinds the question names as
// theirs, so the loop proposes changes to those.

import { harness, type Program } from "@harness/sdk";

interface Decision {
  question: string;
  records: string[];
  model?: string;
  maxTokens?: number;
  recall?: Program;
}

// GRANT is what the loop may spend, in micro-USD.
const GRANT = 2_000_000;

export default function decide(input: Decision): { answer: string } {
  const reply = harness.rlmQuery({
    question: input.question,
    context: { records: input.records },
    model: input.model,
    maxTokens: input.maxTokens,
    recall: input.recall,
    grant: GRANT,
  });
  return { answer: reply.answer };
}
