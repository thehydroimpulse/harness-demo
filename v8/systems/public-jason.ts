// Public Jason, ported from its Composer symphony (glud/cmd/glud/symphonies/public-stuff.json).
// parity_test.go checks that it holds what the symphony holds at every session.
import { equal, selectBottom, selectTop, weighted } from "@harness/engine";
import type { Step, Weights } from "@harness/engine";

export const universe = ["AGG", "BIL", "BND", "BTAL", "CORP", "DBO", "DOG", "DRN", "DRV", "EEM", "FNGS", "IEF", "IWM", "IYR", "KMLM", "PSQ", "QID", "QQQ", "RWM", "SCO", "SH", "SMH", "SOXL", "SOXX", "SPXL", "SPY", "SQQQ", "SRTY", "TBF", "TBT", "TECL", "TECS", "TLT", "TMF", "TMV", "TQQQ", "UPRO", "URTY", "UVXY", "VIXM", "VIXY", "VOX", "VPU", "VTV", "VWO", "XLF", "XLK", "XLP"];

export default function decide(at: Step): Weights {
  return collection(at);
}

// Public Stuff Jason Doesn't Hate Collection
function collection(at: Step): Weights {
  return equal(tqqqVsPsq(at), fourCorners(at), holyGrailSimplified(at), simple20dBndVs60dSh(at), tqqqForTheLongTerm(at), tqqqOrNotNonDegenGamblerVariant(at), wam(at), holyGrailRevamped(at), whatMoreDoYouNeed(at), kmlm(at));
}

// TQQQ vs PSQ
function tqqqVsPsq(at: Step): Weights {
  if (at.rsi("IEF", 10) > at.rsi("PSQ", 20)) return selectBottom(at, 1, [group30_70, group20_80, group10_90, "TQQQ"], "rsi", 5);
  return selectBottom(at, 1, [group70_30, group80_20, group90_10, "PSQ"], "rsi", 5);
}

// 30/70
function group30_70(at: Step): Weights {
  return weighted([0.3, { PSQ: 1 }], [0.7, { TQQQ: 1 }]);
}

// 20/80
function group20_80(at: Step): Weights {
  return weighted([0.2, { PSQ: 1 }], [0.8, { TQQQ: 1 }]);
}

// 10/90
function group10_90(at: Step): Weights {
  return weighted([0.1, { PSQ: 1 }], [0.9, { TQQQ: 1 }]);
}

// 70/30
function group70_30(at: Step): Weights {
  return weighted([0.7, { PSQ: 1 }], [0.3, { TQQQ: 1 }]);
}

// 80/20
function group80_20(at: Step): Weights {
  return weighted([0.8, { PSQ: 1 }], [0.2, { TQQQ: 1 }]);
}

// 90/10
function group90_10(at: Step): Weights {
  return weighted([0.9, { PSQ: 1 }], [0.1, { TQQQ: 1 }]);
}

// Four Corners
function fourCorners(at: Step): Weights {
  if (at.rsi("QQQ", 10) < 31) return oversoldBounce(at);
  if (at.rsi("QQQ", 10) > 78) return overboughtPop(at);
  return coreLogic(at);
}

// [Quick] Oversold Bounce
function oversoldBounce(at: Step): Weights {
  return { TECL: 1 };
}

// [Quick] Overbought Pop
function overboughtPop(at: Step): Weights {
  return { VIXY: 1 };
}

// Core Logic (2x2)
function coreLogic(at: Step): Weights {
  if (at.rsi("QQQ", 100) > at.rsi("VPU", 100)) {
    if (at.cumulativeReturn("CORP", 60) > at.cumulativeReturn("BIL", 60)) return bullMarket(at);
    return hedge(at);
  }
  if (at.cumulativeReturn("CORP", 60) > at.cumulativeReturn("BIL", 60)) return bearHedge(at);
  return bearMarket(at);
}

// Bull Market
function bullMarket(at: Step): Weights {
  return { TQQQ: 1 };
}

// Hedge
function hedge(at: Step): Weights {
  if (at.rsi("IEF", 7) > at.rsi("PSQ", 20)) return { TQQQ: 1 };
  return { BTAL: 1 };
}

// Hedge
function bearHedge(at: Step): Weights {
  return { VWO: 1 };
}

// Bear Market
function bearMarket(at: Step): Weights {
  return { PSQ: 1 };
}

// Holy Grail Simplified
function holyGrailSimplified(at: Step): Weights {
  if (at.close("TQQQ") > at.sma("TQQQ", 200)) {
    if (at.rsi("QQQ", 10) > 80) return { UVXY: 1 };
    return { TQQQ: 1 };
  }
  if (at.rsi("TQQQ", 10) < 31) return { TECL: 1 };
  if (at.rsi("UPRO", 10) < 31) return { UPRO: 1 };
  if (at.close("TQQQ") > at.sma("TQQQ", 20)) return { TQQQ: 1 };
  return selectTop(at, 1, ["TLT", "SQQQ"], "rsi", 10);
}

// Simple 20d BND vs 60d SH
function simple20dBndVs60dSh(at: Step): Weights {
  if (at.rsi("QQQ", 10) > 81) return { VIXY: 1 };
  if (at.rsi("SPY", 10) > 80) return { VIXY: 1 };
  if (at.rsi("QQQ", 10) < 31) return { TECL: 1 };
  if (at.rsi("SPY", 10) < 30) return { UPRO: 1 };
  if (at.rsi("SPY", 60) > 61) return { SPY: 1 };
  if (at.cumulativeReturn("TQQQ", 6) < -10.5) {
    if (at.cumulativeReturn("TQQQ", 1) > 5.5) return { VIXY: 1 };
    return group20dBndVs60dSh(at);
  }
  return group20dBndVs60dSh(at);
}

// 20d BND vs 60d SH
function group20dBndVs60dSh(at: Step): Weights {
  if (at.rsi("BND", 20) > at.rsi("SH", 60)) {
    if (at.close("SPY") > at.sma("SPY", 200)) return { TQQQ: 1 };
    if (at.close("TQQQ") > at.sma("TQQQ", 20)) {
      if (at.rsi("PSQ", 10) < 30) return { PSQ: 1 };
      return { TQQQ: 1 };
    }
    return { BIL: 1 };
  }
  return { BIL: 1 };
}

// TQQQ For The Long Term (Reddit Post Link)
function tqqqForTheLongTerm(at: Step): Weights {
  if (at.close("SPY") > at.sma("SPY", 200)) {
    if (at.rsi("TQQQ", 10) > 79) return { UVXY: 1 };
    if (at.rsi("SPXL", 10) > 80) return { UVXY: 1 };
    return { TQQQ: 1 };
  }
  if (at.rsi("TQQQ", 10) < 31) return { TECL: 1 };
  if (at.rsi("SPY", 10) < 30) return { UPRO: 1 };
  if (at.close("TQQQ") < at.sma("TQQQ", 20)) return selectTop(at, 1, ["SQQQ", "TLT"], "rsi", 10);
  if (at.rsi("SQQQ", 10) < 31) return { SQQQ: 1 };
  return { TQQQ: 1 };
}

// TQQQ or Not - Non-Degen Gambler Variant
function tqqqOrNotNonDegenGamblerVariant(at: Step): Weights {
  if (at.rsi("TQQQ", 10) > 79) return { BIL: 1 };
  return hugeVolatility(at);
}

// Huge volatility
function hugeVolatility(at: Step): Weights {
  if (at.cumulativeReturn("TQQQ", 6) < -13) {
    if (at.cumulativeReturn("TQQQ", 1) > 6) return { BIL: 1 };
    return meanRev(at);
  }
  return normalMarket(at);
}

// Mean Rev
function meanRev(at: Step): Weights {
  if (at.rsi("TQQQ", 10) < 32) return { TQQQ: 1 };
  if (at.maxDrawdown("TMF", 10) < 7) return { TQQQ: 1 };
  return { BIL: 1 };
}

// Normal market
function normalMarket(at: Step): Weights {
  if (at.maxDrawdown("QQQ", 10) > 6) return { BIL: 1 };
  if (at.maxDrawdown("TMF", 10) > 7) return { BIL: 1 };
  if (at.close("QQQ") > at.sma("QQQ", 25)) return { TQQQ: 1 };
  if (at.rsi("SPY", 60) > 50) return bondStock(at);
  return bondMidTermLongTerm(at);
}

// Bond > Stock
function bondStock(at: Step): Weights {
  if (at.rsi("BND", 45) > at.rsi("SPY", 45)) return { TQQQ: 1 };
  return { BIL: 1 };
}

// Bond Mid-term < Long-term
function bondMidTermLongTerm(at: Step): Weights {
  if (at.rsi("IEF", 200) < at.rsi("TLT", 200)) {
    if (at.rsi("BND", 45) > at.rsi("SPY", 45)) return { TQQQ: 1 };
    return { BIL: 1 };
  }
  return { BIL: 1 };
}

// WAM
function wam(at: Step): Weights {
  if (at.rsi("VIXM", 14) > 70) return { BIL: 1 };
  return selectTop(at, 1, [mutedWamCore, wamCore, "QQQ"], "averageReturn", 5);
}

// Muted WAMCore
function mutedWamCore(at: Step): Weights {
  if (at.rsi("AGG", 15) > at.rsi("QQQ", 15)) return mutedBull(at);
  return mutedBear(at);
}

// Muted Bull
function mutedBull(at: Step): Weights {
  return selectBottom(at, 3, ["XLK", "QQQ", "IYR", "IWM", "SOXX", "EEM"], "averageReturn", 4);
}

// Muted Bear
function mutedBear(at: Step): Weights {
  return selectBottom(at, 3, ["PSQ", "DOG", "SH", "RWM", "TBF"], "averageReturn", 4);
}

// WAMCore
function wamCore(at: Step): Weights {
  if (at.rsi("AGG", 15) > at.rsi("QQQ", 15)) return bull(at);
  return bear(at);
}

// Bull
function bull(at: Step): Weights {
  return selectBottom(at, 2, ["TECL", "TQQQ", "DRN", "URTY", "SOXL"], "averageReturn", 4);
}

// Bear
function bear(at: Step): Weights {
  return selectBottom(at, 3, ["TECS", "SQQQ", "DRV", "SRTY", "TMV"], "averageReturn", 4);
}

// Holy Grail Revamped
function holyGrailRevamped(at: Step): Weights {
  if (at.close("SPY") > at.sma("SPY", 200)) {
    if (at.rsi("SPY", 10) > 80) return { VIXY: 1 };
    if (at.rsi("QQQ", 10) > 79) return { VIXY: 1 };
    if (at.rsi("VTV", 10) > 80) return volatility(at);
    if (at.rsi("VOX", 10) > 79) return volatility(at);
    if (at.rsi("XLK", 10) > 80) return volatility(at);
    if (at.rsi("XLF", 10) > 81) return volatility(at);
    if (at.rsi("FNGS", 10) > 81) return volatility(at);
    return group20dAggVs60dSh(at);
  }
  if (at.rsi("SOXX", 10) < 30) return { SOXL: 1 };
  if (at.rsi("QQQ", 10) < 30) return { TECL: 1 };
  if (at.rsi("SPY", 10) < 30) return { UPRO: 1 };
  if (at.cumulativeReturn("QQQ", 60) < -12) return { BIL: 1 };
  if (at.close("TQQQ") > at.sma("TQQQ", 20)) {
    if (at.rsi("PSQ", 10) < 35) return { PSQ: 1 };
    return group20dAggVs60dSh(at);
  }
  if (at.rsi("IEF", 10) > at.rsi("PSQ", 20)) return { PSQ: 1 };
  return { SQQQ: 1 };
}

// Volatility
function volatility(at: Step): Weights {
  return equal({ VIXY: 1 }, { PSQ: 1 });
}

// 20d AGG vs 60d SH
function group20dAggVs60dSh(at: Step): Weights {
  if (at.rsi("AGG", 20) > at.rsi("SH", 60)) return { TQQQ: 1 };
  return { PSQ: 1 };
}

// What More Do You Need?
function whatMoreDoYouNeed(at: Step): Weights {
  if (at.rsi("QQQ", 10) > 80) return { UVXY: 1 };
  if (at.rsi("SPY", 10) > 80) return { UVXY: 1 };
  if (at.rsi("TQQQ", 10) < 31) return { TECL: 1 };
  if (at.rsi("IEF", 10) > at.rsi("PSQ", 20)) return { TQQQ: 1 };
  if (at.close("SPY") > at.sma("SPY", 200)) return equal({ XLP: 1 }, selectTop(at, 1, ["SCO", "DBO", "XLP"], "rsi", 20));
  return equal({ SQQQ: 1 }, { TECS: 1 });
}

// KMLM | Technology
function kmlm(at: Step): Weights {
  return equal(xlk(at), spy(at), smh(at));
}

// XLK
function xlk(at: Step): Weights {
  if (at.rsi("XLK", 10) > at.rsi("KMLM", 10)) return { TECL: 1 };
  return group20dSma(at);
}

// 20d SMA
function group20dSma(at: Step): Weights {
  if (at.close("KMLM") < at.sma("KMLM", 20)) return { TECL: 1 };
  return equal({ TBF: 1 }, { TBT: 1 }, { PSQ: 1 }, { QID: 1 });
}

// SPY
function spy(at: Step): Weights {
  if (at.rsi("SPY", 10) > at.rsi("KMLM", 10)) return { TECL: 1 };
  return group20dSma(at);
}

// SMH
function smh(at: Step): Weights {
  if (at.rsi("SMH", 10) > at.rsi("KMLM", 10)) return { TECL: 1 };
  return group20dSma(at);
}
