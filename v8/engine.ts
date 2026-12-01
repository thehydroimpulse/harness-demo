// @harness/engine is what a system reads. A system is a module whose default
// export takes the step it runs at and returns target weights, such as
// { TQQQ: 1 } or { QQQ: 0.5, BIL: 0.5 }. Weights must not be negative or sum
// past 1, and the rest is cash. Every read is as of the step, so a backtest
// and a live run of the same system give the same weights.
//
// A system also exports universe, the funds it reads, and may export
// corridor: how far a fund's weight may drift from its target, as a
// fraction of the account, before every fund is traded back. Without one it
// trades back to target at every session.
//
// A step reads each fund's latest price at 3:45 PM ET (12:45 on early
// closes), the time Composer reads a symphony, and its past closes before
// that. Returns and drawdowns are in percent, as Composer gives them.

// Weights is the fraction of the portfolio to hold in each fund.
export type Weights = Record<string, number>;

// Step is one session a system runs at. Each read throws for a fund outside
// the system's universe or one with too little history, and a session
// whose decision throws before the first decision is part of the warm-up.
export interface Step {
  // session is the session's date, such as "2026-11-27".
  readonly session: string;
  // close returns the fund's latest price.
  close(ticker: string): number;
  // sma returns the average of the fund's last n prices.
  sma(ticker: string, n: number): number;
  // rsi returns the fund's n session relative strength, from 0 to 100,
  // smoothed over its whole history as Composer does.
  rsi(ticker: string, n: number): number;
  // cumulativeReturn returns the fund's return over the last n sessions.
  cumulativeReturn(ticker: string, n: number): number;
  // maxDrawdown returns the fund's largest fall from a high over the last
  // n sessions.
  maxDrawdown(ticker: string, n: number): number;
  // averageReturn returns the mean of the fund's last n daily returns.
  averageReturn(ticker: string, n: number): number;
  // back returns the step n sessions earlier.
  back(n: number): Step;
}

// Series is the four indicators of a series of values, such as a curve.
export interface Series {
  rsi(n: number): number;
  cumulativeReturn(n: number): number;
  maxDrawdown(n: number): number;
  averageReturn(n: number): number;
}

// __return returns the return of one unit held in decide's weights at the
// step then, from then's close to the next step's, now. The host keeps it by
// session for every step before the one the system runs at, since a curve
// reads the same past sessions again at every step after.
declare function __return(then: Step, now: Step, decide: (at: Step) => Weights): number;

// series returns the indicators of values, oldest first, read the same way
// a step reads a fund's closes. Each is the same arithmetic, in the same
// order, as glud's Indicator.Value, so a curve measures here to the same
// number it would there. Each throws without enough values.
export function series(values: number[]): Series {
  const need = (n: number, ok: boolean, name: string) => {
    if (!Number.isInteger(n) || !ok) throw new Error(`not enough values for ${name}(${n})`);
  };
  const last = values.length - 1;
  return {
    rsi(n) {
      need(n, n > 0 && values.length >= n + 1, "rsi");
      let gain = 0;
      let loss = 0;
      for (let i = 1; i <= n; i++) {
        const move = values[i] - values[i - 1];
        if (move > 0) gain = gain + move;
        else loss = loss - move;
      }
      gain /= n;
      loss /= n;
      for (let i = n + 1; i < values.length; i++) {
        const move = values[i] - values[i - 1];
        const g = move > 0 ? move : 0;
        const l = move > 0 ? 0 : 0 - move;
        gain = (gain * (n - 1) + g) / n;
        loss = (loss * (n - 1) + l) / n;
      }
      return loss === 0 ? 100 : 100 - 100 / (1 + gain / loss);
    },
    cumulativeReturn(n) {
      need(n, n >= 0 && last - n >= 0 && values[last - n] > 0, "return");
      return (values[last] / values[last - n] - 1) * 100;
    },
    maxDrawdown(n) {
      need(n, n > 0 && values.length >= n + 1, "drawdown");
      let peak = 0;
      let worst = 0;
      for (let i = last - n; i <= last; i++) {
        peak = Math.max(peak, values[i]);
        if (peak > 0) worst = Math.max(worst, (1 - values[i] / peak) * 100);
      }
      return worst;
    },
    averageReturn(n) {
      need(n, n > 0 && values.length >= n + 1, "avg return");
      let sum = 0;
      for (let i = last - n; i < last; i++) sum += values[i + 1] / values[i] - 1;
      return (sum / n) * 100;
    },
  };
}

// curve returns the value of one unit held in decide's weights over the last
// days sessions, traded back to them at each close, oldest first, from 1.
export function curve(at: Step, days: number, decide: (at: Step) => Weights): number[] {
  const out = [1];
  for (let lag = days; lag >= 1; lag--) {
    out.push(out[out.length - 1] * (1 + __return(at.back(lag), at.back(lag - 1), decide)));
  }
  return out;
}

// equal splits the portfolio equally among the weights.
export function equal(...parts: Weights[]): Weights {
  return weighted(...parts.map((w): [number, Weights] => [1 / parts.length, w]));
}

// weighted adds up the weights, each scaled by its share.
export function weighted(...parts: [number, Weights][]): Weights {
  const out: Weights = {};
  for (const [share, w] of parts) {
    for (const [ticker, x] of Object.entries(w)) {
      out[ticker] = (out[ticker] ?? 0) + share * x;
    }
  }
  return out;
}

// Indicator is a read a filter ranks its options by.
export type Indicator = "rsi" | "cumulativeReturn" | "maxDrawdown" | "averageReturn";

// Option is what a filter picks among: a fund, ranked by the indicator of
// its own closes, or a decision, ranked by the indicator of its curve over
// the last max(4n, 40) sessions, as Composer ranks a group.
export type Option = string | ((at: Step) => Weights);

// selectTop holds the count options with the highest indicator equally.
// Ties keep the options' order.
export function selectTop(at: Step, count: number, options: Option[], indicator: Indicator, n: number): Weights {
  return select(at, count, options, indicator, n, true);
}

// selectBottom holds the count options with the lowest indicator equally.
// Ties keep the options' order.
export function selectBottom(at: Step, count: number, options: Option[], indicator: Indicator, n: number): Weights {
  return select(at, count, options, indicator, n, false);
}

function select(at: Step, count: number, options: Option[], indicator: Indicator, n: number, highest: boolean): Weights {
  const scored = options.map((option) => ({
    option,
    value: typeof option === "string" ? at[indicator](option, n) : series(curve(at, Math.max(4 * n, 40), option))[indicator](n),
  }));
  scored.sort((a, b) => (highest ? b.value - a.value : a.value - b.value));
  return equal(...scored.slice(0, count).map(({ option }) => (typeof option === "string" ? { [option]: 1 } : option(at))));
}
