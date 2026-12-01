import type { Step } from "@harness/engine";

// An example of the shape, not a strategy: hold TQQQ well above QQQ's 200
// day average, QQQ just above it, and T-bills below it.
export const universe = ["QQQ", "TQQQ", "BIL"];

export default function decide(at: Step) {
  const close = at.close("QQQ");
  const sma = at.sma("QQQ", 200);
  if (close > sma * 1.03) return { TQQQ: 1 };
  if (close > sma) return { QQQ: 1 };
  return { BIL: 1 };
}
