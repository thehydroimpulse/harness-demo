// Runs before any program or system and makes the clock and randomness fail,
// so a rerun gives the same result. A program reads the time through
// host.now(), and a system through the step it runs at.
"use strict";

const __Date = Date;
const __nondeterministic = (name) => () => {
  throw new Error(`${name} differs on a rerun: use host.now() or the step's session`);
};

globalThis.Date = class extends __Date {
  constructor(...args) {
    if (args.length === 0) __nondeterministic("new Date()")();
    super(...args);
  }
  static now = __nondeterministic("Date.now()");
};
Math.random = __nondeterministic("Math.random()");
