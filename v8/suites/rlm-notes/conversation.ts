// A conversation of several messages, each answered by the RLM loop. A
// message first keeps the notes it comes with, then runs the loop. A fresh
// message starts a new conversation, which knows only the notes kept before
// it. Any other goes on with the one before. The result is the last answer,
// each message's conversation, and every note kept by the end.

import { record, harness, type HarnessRecord, type Message, type Program } from "@harness/sdk";

interface Conversation {
  context: unknown;
  messages: { text: string; fresh: boolean; before: unknown[] }[];
  model?: string;
  maxTokens?: number;
  recall?: Program;
}

interface Answers {
  answer: string;
  conversations: Message[][];
  notes: HarnessRecord[];
}

// GRANT is what each message's loop may spend, in micro-USD.
const GRANT = 2_000_000;

export default function conversation(input: Conversation): Answers {
  let history: Message[] = [];
  let answer = "";
  const conversations: Message[][] = [];
  input.messages.forEach((m, i) => {
    if (m.before.length > 0) {
      record.commit({ writes: m.before.map((body, k) => ({ id: `eval-before-${i}-${k}`, kind: "note", body })) });
    }
    const reply = harness.rlmQuery({
      question: m.text,
      context: input.context,
      history: m.fresh || i === 0 ? undefined : history,
      model: input.model,
      maxTokens: input.maxTokens,
      recall: input.recall,
      grant: GRANT,
    });
    history = reply.messages;
    answer = reply.answer;
    conversations.push(reply.messages);
  });
  return { answer, conversations, notes: record.search({ kind: "note" }) };
}
