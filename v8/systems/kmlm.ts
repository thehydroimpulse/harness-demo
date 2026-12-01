// KMLM, ported from its Composer symphony (glud/cmd/glud/symphonies/kmlm.json).
// parity_test.go checks that it holds what the symphony holds at every session.
import { selectBottom, selectTop } from "@harness/engine";
import type { Step, Weights } from "@harness/engine";

export const universe = ["FAS", "KMLM", "LABU", "QQQE", "SOXL", "SPXL", "SPY", "SQQQ", "SVIX", "TECL", "TLT", "TQQQ", "UVXY", "VOOG", "VOOV", "VOX", "VTV", "XLK", "XLP", "XLY"];

// Composer trades back to target only when a fund drifts this far.
export const corridor = 0.1;

export default function decide(at: Step): Weights {
  return kmlmSwitcher(at);
}

// KMLM switcher (single pops)| BT 4/13/22 = A.R. 466% / D.D. 22%
function kmlmSwitcher(at: Step): Weights {
  if (at.rsi("QQQE", 10) > 79) return { UVXY: 1 };
  if (at.rsi("VTV", 10) > 79) return { UVXY: 1 };
  if (at.rsi("VOX", 10) > 79) return { UVXY: 1 };
  if (at.rsi("TECL", 10) > 79) return { UVXY: 1 };
  if (at.rsi("VOOG", 10) > 79) return { UVXY: 1 };
  if (at.rsi("VOOV", 10) > 79) return { UVXY: 1 };
  if (at.rsi("XLP", 10) > 75) return { UVXY: 1 };
  if (at.rsi("TQQQ", 10) > 79) return { UVXY: 1 };
  if (at.rsi("XLY", 10) > 80) return { UVXY: 1 };
  if (at.rsi("FAS", 10) > 80) return { UVXY: 1 };
  if (at.rsi("SPY", 10) > 80) return { UVXY: 1 };
  return combinedPopBot(at);
}

// Combined Pop Bot
function combinedPopBot(at: Step): Weights {
  if (at.rsi("TQQQ", 10) < 30) return { TECL: 1 };
  if (at.rsi("SOXL", 10) < 30) return { SOXL: 1 };
  if (at.rsi("SPXL", 10) < 30) return { SPXL: 1 };
  if (at.rsi("LABU", 10) < 25) return { LABU: 1 };
  return kmlmSwitcherTeclSvixOrLSRotator(at);
}

// KMLM switcher: TECL, SVIX, or L/S Rotator | BT 4/13/22 = AR 164% / DD 22.2%
function kmlmSwitcherTeclSvixOrLSRotator(at: Step): Weights {
  if (at.rsi("XLK", 10) > at.rsi("KMLM", 10)) return selectBottom(at, 2, ["TECL", "SOXL", "SVIX"], "rsi", 10);
  return selectTop(at, 1, ["SQQQ", "TLT"], "rsi", 10);
}
