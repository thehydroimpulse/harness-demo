// The host side of a program, run before the program's own script. A program
// is a module whose default export takes its input and may be async; it
// reaches the outside world through @harness/sdk (sdk.ts), which calls host.
// A program written before the SDK defines main(input, host) instead.
// Everything that could differ on a rerun goes through host, so a rerun takes
// the same path. deterministic.js runs first and takes away the clock and
// randomness.
"use strict";

const __call = (kind, request) => {
  const reply = JSON.parse(__host(kind, JSON.stringify(request ?? {})));
  if (reply.error !== undefined) {
    const err = new Error(reply.error);
    if (reply.stale) err.stale = true;
    if (reply.reserved) err.reserved = true;
    if (reply.failed) err.failed = true;
    throw err;
  }
  return reply.value;
};

const host = Object.freeze({
  // now returns the time, the same at the same place on a rerun.
  now: () => new Date(__call("now")),
  // query returns the latest version of records:
  // {id, kind, prefix, where, search, limit}, each narrowing them.
  query: (q) => __call("query", q) ?? [],
  // commit applies {writes, refs, reads} and returns the versions it wrote.
  // When a record it read has a newer version it throws an error with
  // stale set, and writes nothing.
  commit: (t) => __call("commit", t) ?? [],
  // commitOnce commits once across every scope under key.
  commitOnce: (key, t) => __call("commitOnce", { key, transition: t }) ?? [],
  // dialog asks the model once: {model, system, functions, messages, maxTokens}.
  // It returns {message, stop, text, calls, usage, cost}. A rerun gets the
  // same reply without paying again.
  dialog: (prompt) => __call("dialog", prompt),
  // tool calls a host tool once, such as glud's trend, and returns its output.
  // A tool that answers with a failure throws an error with failed set.
  tool: (name, input) => __call("tool", { name, input: input ?? {} }),
  // spawn starts a child scope: {program: {name, version}, input, grant}. The
  // grant, in micro-USD, comes out of what this scope has left. It returns the
  // child's id.
  spawn: (child) => __call("spawn", child),
  // join returns a child's result. While the child runs, this scope waits and
  // runs again from the top once it finishes. A child that faulted throws an
  // error with failed set.
  join: (child) => __call("join", { child }),
  // subscribe keeps what this scope listens to, by name: {name, on, run,
  // grant, once}. on matches records ({kind, prefix, where}) or a time ({at}
  // or {cron, zone}). Each batch of events starts a run of the program run
  // names, as a child of this scope, or resumes this scope when run is unset.
  // Subscribing again with the same fields writes nothing.
  subscribe: (sub) => {
    const at = sub?.on?.at;
    const on = at instanceof __Date ? { ...sub.on, at: at.toISOString() } : sub?.on;
    return __call("subscribe", { ...sub, on });
  },
  // park parks this scope until something reaches its inbox, and returns all
  // that did, oldest first: [{from, note, events, data}]. A resume says what
  // woke it; a spawned child that finished says done or faulted. The rerun
  // carries on past it with the same answer.
  park: () => __call("park") ?? [],
  // resume puts {note, events, data} in another scope's inbox: this scope's
  // parent, as a batch run resumes its agent, or the parent's other children.
  resume: (scope, resume) => {
    __call("resume", { target: scope, resume: resume ?? {} });
  },
  // scope returns this scope's {id, parent}, which never change.
  scope: () => __call("scope"),
});

function __run(input) {
  return main(JSON.parse(input), host);
}
