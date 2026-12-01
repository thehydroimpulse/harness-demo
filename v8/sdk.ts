// @harness/sdk: what a program reaches the world through, grouped under four
// nouns that share verbs. record reads and writes records. Program runs other
// programs and tools. Scope is this run, what wakes it and who it wakes.
// Harness is everything that calls a model.
//
// A program is a module whose default export takes its input:
//
//   import { record, harness } from "@harness/sdk";
//   export default function main(input: { question: string }) { ... }
//
// Every call goes through the host the v8 engine's prelude defines and is
// journaled: a rerun gets the same replies, so it takes the same path.

export interface RecordVersion {
  id: string;
  version: number;
}

export interface HarnessRecord extends RecordVersion {
  kind: string;
  body: unknown;
  // The scope that wrote this version, or empty when a person did.
  scope: string;
  // The person who wrote this version, when a person did.
  person?: string;
  at: string;
}

// Selects the latest version of records. Each field set narrows them. They
// come in id order, or best match first with search.
export interface Query {
  id?: string;
  kind?: string;
  // Ids that start with it, such as "check/kmlm/".
  prefix?: string;
  // A JSON object each body contains: { fund: "QQQ" }, or { tags: ["fx"] }
  // for a list that has "fx".
  where?: object;
  // Any of its words in the id or body, ranked by how well they match.
  search?: string;
  limit?: number;
}

export interface Write {
  id: string;
  kind: string;
  body: unknown;
}

export interface Transition {
  writes: Write[];
  refs?: { from: string; to: RecordVersion; label: string }[];
  reads?: RecordVersion[];
}

// One turn of a conversation. A user message has text, the results of the
// calls in the turn before it, or both. A system message has instructions for
// the turns after it, which leave the system prompt and the cache as they
// are. An assistant message is a turn the model took, exactly as its provider
// returned it: send it back unchanged.
export type Message =
  | { role: "user"; text?: string; results?: Result[] }
  | { role: "system"; text: string }
  | { role: "assistant"; turn: unknown };

// A function the model may call. input is the JSON Schema of its input.
export interface ModelFunction {
  name: string;
  description: string;
  input: object;
}

export interface Call {
  id: string;
  name: string;
  input: unknown;
}

export interface Result {
  call: string;
  output: string;
  failed?: boolean;
}

export interface Prompt {
  model: string;
  // The same for a whole conversation. Instructions for a later turn go in
  // a system message.
  system: string;
  functions?: ModelFunction[];
  messages: Message[];
  // How many of the first messages stay the same across conversations, such
  // as a goal's charter. The provider caches through them.
  head?: number;
  maxTokens: number;
}

export interface Reply {
  // The model's turn, to append as is to the next prompt.
  message: Message;
  // end when the model finished its turn, with or without calls. `max_tokens`,
  // refusal or the provider's own reason when not.
  stop: string;
  text: string;
  calls?: Call[];
  usage: { input: number; output: number; cacheRead: number; cacheWrite: number };
  // In micro-USD.
  cost: number;
}

// An exact program: its name and version.
export interface Program {
  name: string;
  version: string;
}

// An error a call throws: stale when a commit read an old version, reserved
// when it wrote what only a person writes, so the change is proposed instead,
// and failed when a tool answered with a failure or a child faulted.
export interface HostError extends Error {
  stale?: boolean;
  reserved?: boolean;
  failed?: boolean;
}

// What a subscription matches: new versions of the records a query selects,
// or a time, once at at or on a cron line in zone.
export type On =
  | { kind?: string; prefix?: string; where?: object }
  | { at: Date | string }
  | { cron: string; zone?: string };

// What a scope listens to, kept by name. Each batch of events starts a run of
// run, as a child of the scope, or resumes the scope when run is unset. A
// once subscription retires after its first batch.
export interface Subscription {
  name: string;
  on: On;
  run?: Program;
  grant?: number;
  once?: boolean;
}

// What a batch run gets: the subscription's name and its events, oldest
// first.
export interface Batch {
  sub: string;
  events: HarnessRecord[];
  // The version of the goal a goal's wake serves.
  goal?: RecordVersion;
}

// What park returns: a resume another scope sent, or a spawned child that
// finished ("done", or "faulted: ...").
export interface Resume {
  from: string;
  note?: string;
  events?: RecordVersion[];
  data?: unknown;
}

// The host the prelude defines: the journaled calls underneath the nouns.
// A cell hands it to the code a model writes.
export interface Host {
  now(): Date;
  query(q: Query): HarnessRecord[];
  commit(t: Transition): RecordVersion[];
  commitOnce(key: string, t: Transition): RecordVersion[];
  dialog(p: Prompt): Reply;
  tool(name: string, input?: object): unknown;
  spawn(child: { program: Program; input: unknown; grant: number }): string;
  join(child: string): unknown;
  subscribe(sub: Subscription): RecordVersion;
  park(): Resume[];
  resume(scope: string, resume: Omit<Resume, "from">): void;
  scope(): { id: string; parent: string };
}

declare const host: Host;

// What a child may spend, in micro-USD, out of what this scope has left.
export interface Grant {
  grant?: number;
}

export const record = {
  // search returns the latest version of the records q selects.
  search: (q: Query): HarnessRecord[] => host.query(q),
  // get returns the latest version of one record.
  get: (id: string): HarnessRecord | undefined => host.query({ id })[0],
  // put writes one record and returns its new version.
  put: (id: string, kind: string, body: unknown): RecordVersion => host.commit({ writes: [{ id, kind, body }] })[0],
  // commit applies writes, refs and reads at once. When a record it read has
  // a newer version it throws an error with stale set, and writes nothing.
  commit: (t: Transition): RecordVersion[] => host.commit(t),
  // commitOnce commits once across every scope under key.
  commitOnce: (key: string, t: Transition): RecordVersion[] => host.commitOnce(key, t),
  // propose keeps t as the open proposal id, for a person to accept or
  // reject. Accepting it applies t with the reads it lists, so a proposal on
  // a version that changed since cannot land.
  propose: (id: string, reason: string, t: Transition): RecordVersion =>
    host.commit({ writes: [{ id, kind: "proposal", body: { transition: t, reason, status: "open" } }] })[0],
};

export const program = {
  // call runs p as a child scope on input and returns what it returned.
  // While the child runs, this scope parks and runs again from the top once
  // it finishes. A child that faulted throws an error with failed set.
  call: <T = unknown>(p: Program, input: unknown, { grant = 0 }: Grant = {}): T =>
    host.join(host.spawn({ program: p, input, grant })) as T,
  // tool calls a host tool by name once and returns its output. A tool that
  // returns a failure throws an error with failed set. Programs call glud's
  // tools through @harness/market, which types each one and calls this.
  tool: <T = unknown>(name: string, input?: object): T => host.tool(name, input) as T,
};

export const scope = {
  // id is this scope's id.
  get id(): string {
    return host.scope().id;
  },
  // parent is the id of the scope that started this one, or "" at the top.
  get parent(): string {
    return host.scope().parent;
  },
  // now returns the time, the same at the same place on a rerun.
  now: (): Date => host.now(),
  // subscribe keeps what this scope listens to, by name. Subscribing again
  // with the same fields writes nothing.
  subscribe: (sub: Subscription): RecordVersion => host.subscribe(sub),
  // park parks this scope until something reaches its inbox, and returns all
  // that did, oldest first. The rerun carries on past it with the same answer.
  park: (): Resume[] => host.park(),
  // resume puts a resume in another scope's inbox: this scope's parent, as a
  // batch run resumes its agent, or the parent's other children.
  resume: (target: string, resume: Omit<Resume, "from"> = {}): void => host.resume(target, resume),
};

// The programs harness provides on dialog.
export const LLM: Program = { name: "llm", version: "v1" };
export const RLM: Program = { name: "rlm", version: "v1" };
export const JUDGE: Program = { name: "judge", version: "v1" };

// The default model of the provided programs.
export const MODEL = "anthropic/claude-opus-5.5";

export interface LLMQuery extends Grant {
  prompt: string;
  system?: string;
  model?: string;
  maxTokens?: number;
}

export interface RLMQuery extends Grant {
  question: string;
  // The conversation so far, to go on with: the messages of an earlier
  // answer. Without it the loop starts a new conversation.
  history?: Message[];
  // What every cell gets as input, such as the data to look through.
  context?: unknown;
  // Messages that open every conversation the same way, such as a goal's
  // charter, cached across conversations. A conversation that goes on from
  // history already starts with them.
  head?: Message[];
  // The TypeScript declarations of what a cell's market offers, for the
  // prompt.
  tools?: string;
  model?: string;
  maxTurns?: number;
  maxTokens?: number;
  // What each cell may spend, out of the loop's grant.
  cellGrant?: number;
  // The program a cell's recall(question) runs.
  recall?: Program;
}

export interface RLMAnswer {
  answer: string;
  turns: number;
  cost: number;
  // The conversation, with the answer last, to go on with.
  messages: Message[];
}

export interface JudgeQuery<O extends string> extends Grant {
  question: string;
  options: readonly O[];
  // What the judge reads to decide, as JSON.
  context?: unknown;
  model?: string;
}

export interface Judgment<O extends string> {
  pick: O;
  why: string;
}

export const harness = {
  // dialog prompts the model once. A rerun gets the same reply without paying
  // again.
  dialog: (p: Prompt): Reply => host.dialog(p),
  // llmQuery sends the model one question and returns its text.
  llmQuery: ({ grant, ...q }: LLMQuery): string => program.call<string>(LLM, q, { grant }),
  // rlmQuery works out an answer with the RLM loop: the model writes code
  // cells until it gives its answer.
  rlmQuery: ({ grant, ...task }: RLMQuery): RLMAnswer => program.call<RLMAnswer>(RLM, task, { grant }),
  // judge picks one of the options and gives the reason in a line.
  judge: <const O extends string>({ grant, ...q }: JudgeQuery<O>): Judgment<O> =>
    program.call<Judgment<O>>(JUDGE, q, { grant }),
};
