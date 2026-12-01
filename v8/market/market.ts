// Code generated from glud's tools by harness/v8/market. DO NOT EDIT.
// go test ./market -update writes it again.

import { program } from "@harness/sdk";

// market calls the host's tools. Each call returns the tool's output. A tool
// that fails throws an error with failed set.
export interface Market {
  /** The TypeScript declarations of the tools that match words, best match first: a path such as "risk.measure", or words from what a tool does. */
  search(words: string): string;
  /** Trades a symphony from 10,000 in cash as Composer does: it reads the symphony on prices at 3:45 PM ET (12:45 on early closes), trades at the close, and rebalances daily or when a fund drifts past the symphony's corridor. Closes are split adjusted, cash dividends are paid in on their ex dates, and the result is scored next to holding one fund over the same sessions. return is the whole run and annual its yearly rate, vol is annualized, max_drawdown the largest fall from a high, worst21 the worst 21 session return, turnover the value traded each year over the average value, in_cash the average fraction held in cash, costs the trading costs paid, spread_costs the part of costs the spreads charged and unquoted the trades with no kept quote, dividends the cash dividends paid in. The digest is the same for the same fills, so two runs can be checked against each other. Pass lines to backtest the symphony with a rule's line moved, such as its 200-day line to 180, next to a run without them, to show what the change would have done. Pass system in place of symphony to backtest a system's TypeScript, which is read and traded the same way. */
  backtest(input: BacktestInput): BacktestOutput;
  /** Cached bars for a fund or breadth-universe ticker, oldest first. Daily transforms use daily closes. Use 15m for intraday closes. */
  bars(input: BarsInput): BarsOutput;
  /** Dated events from today on, in date order, as listed now: FOMC decisions at 2:00 PM New York time, data releases at 8:30 AM (subject is cpi, jobs, gdp or pce), and earnings reports of the tracked companies (subject is the ticker; detail names the quarter and whether before the open or after the close). */
  calendar(input?: CalendarInput): CalendarOutput;
  /** Your trading day as code reads it now, each item with a key: each symphony's holdings (holds is what it would take if it decided at this read, held is what it took at the last close and holds until the next close, since trades happen only at the close), the checks that stand differently than at the last close (changed), the conditions that could switch at the next close (near, likeliest first), funds against their 200 day line, moves outside the regular session worth a look, option levels the price sits close to, events ahead, your mix and the reads that failed (missing). Moves and distances are fractions; a trigger's move is in percent. */
  day(): DayOutput;
  documents: {
    /** Published documents glud keeps, newest first. fed_release is the Fed's monetary policy press releases: FOMC statements and minutes. sec_filing is the EDGAR quarterly reports and notices of the tracked issuers, by CIK. earnings_release is the results press release each tracked company files when it reports a quarter, by ticker. */
    list(input: DocumentsListInput): DocumentsListOutput;
    /** One document the documents tool listed, by its key. A fed_release comes as its reading: title and paragraphs in order, and for an FOMC statement also its vote (for, against), decision (raise, maintain or lower), change in percentage points, target range (lower, upper, in percent) and dissents (name, preferred), and for FOMC minutes also minutes: the minutes themselves by section (heading, paragraphs), such as Staff Economic Outlook, the policymakers' discussion and Committee Policy Actions. An earnings_release comes as its reading: paragraphs in order, then tables as rows of cells, such as the income statement, and where it reports revenue, net_income and diluted_eps: each the table and row, its label and its cells as written in column order (null when no table row reports it). A 10-Q sec_filing comes as its reading: its items, each with part, item, title, paragraphs and tables, such as part I item 2, management's discussion and analysis. Other documents, those kept before readings, and readings over about 25,000 words come as plain text, cut at about 25,000 words. */
    read(input: DocumentsReadInput): DocumentsReadOutput;
  };
  /** The lines you drew on your charts in glud.app, by ticker: horizontal lines at a price, the levels you watch, and trend lines from one session and price to another. Charts with no drawings are left out. */
  drawings(input?: DrawingsInput): DrawingsOutput;
  filings: {
    /** Consolidated goodwill and supporting EDGAR evidence as of a cutoff. */
    goodwill(input: FilingsGoodwillInput): FilingsGoodwillOutput;
  };
  jobs: {
    /** Each of glud's jobs: its state (never_ran, waiting, running, stalled, interrupted, succeeded or failed), the job it waits for, how far its latest run got (steps of total, the step it reached), its last error and failures in a row, and when it runs next. */
    list(): JobsListOutput;
    /** Starts one of glud's jobs and returns at once. Without days a run picks up where the job left off. With from and through it reads those days again, as for a backfill. The jobs tool shows the run until it ends. */
    run(input: JobsRunInput): JobsRunOutput;
  };
  /** What followed a symphony's check at every past session since all its funds traded, or a fund against its 200 day average at every session since 2003: the percent return of what the check's branch held, or of the measured fund, over each horizon after each session picked. With fund and move, the sessions picked (switched) are those the fund, or moved such as I:VIX since 1990, moved at least min percent from the close before: on a gap the close before it, on a day move that close. With fund and event, the sessions picked (switched) are the closes before each FOMC decision, data release or earnings report since the calendar lists them, measured on the fund, so 1 session holds the event's own reaction. Pick the sessions by how it stood (state same or other), whether it had just switched or crossed, and how close to its line it sat (near: as close as now, or max_gap). Each spread has the count of sessions with that many sessions closed after them, the quantiles asked for, the mean, gains, the share above zero, and reverted, the share that had switched back within the horizon. basis open measures from the next session's open to each open after, the first price a decision at the close can trade at, where close measures close to close. baseline is the whole symphony, or the measured fund, at every session in the same days, to compare with. state and gap are how it stands now. */
  outcomes(input?: OutcomesInput): OutcomesOutput;
  /** How glud's datasets stand: bars (daily bars from the vendor), closes (published from bars), risk (each symphony's risk at each close), blocks (quarter files), trade-prices (each symphony fund's 3:45 PM price, for backtests), trade-quotes (each symphony fund's last bid and ask at 3:45 PM, for spread costs) and agent-days (the market agent's read after each close). complete_through is the last session before the first one not built, so readings past it are missing data. partitions lists only the sessions in the range that are not current, with their state: stale (rebuilding after an input changed), blocked (waiting on an input), pending (before it is expected), due, late (still missing from the vendor) or failing (with its error). current counts the sessions in the range that are current. The range is the last 7 days unless from and through are given. */
  pipeline(input?: PipelineInput): PipelineOutput;
  portfolio: {
    /** Read account state and available valuation at the supplied economic and knowledge cutoffs (RFC 3339). */
    get_state(input: PortfolioGetStateInput): PortfolioGetStateOutput;
    /** Your symphonies held together at the amounts you put in each, or split evenly when none are set: each symphony's share, the funds held across them largest first with their leverage, exposure in units of 1x (net takes inverse funds off, gross adds every fund, and indexes splits both by the index each fund tracks), and the risk of holding the mix unchanged at the latest close. A mix not read since the close comes back at once with measuring true and no risk yet; the risk is there a minute later. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
    mix(): PortfolioMixOutput;
    /** Your broker accounts together as they stand at the latest close: total and cash, the funds held as fractions of the total with their leverage, exposure to each index in units of 1x (net takes inverse funds off, gross adds every fund, a stock is its own index), and the risk of holding them unchanged. performance has the value at each close since the accounts' history starts, a unit value that deposits and withdrawals leave alone, the return and the drop from the peak (drawdown now, max_drawdown the deepest) as fractions. Options and short positions are listed in unmeasured and left out of weights, exposure and risk. A reading not made since the close comes back with measuring true and no risk yet; the risk is there a minute later. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
    risk(input?: PortfolioRiskInput): PortfolioRiskOutput;
  };
  risk: {
    /** The risk of a symphony's holdings at each close, newest first, measured after the close. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
    history(input: RiskHistoryInput): RiskHistoryOutput;
    /** The risk of any mix of funds at a close, such as a planned move to cash or a portfolio's holdings. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
    measure(input: RiskMeasureInput): RiskMeasureOutput;
  };
  /** One period of a FRED series, as available in ALFRED on a date. */
  series(input: SeriesInput): SeriesOutput;
  /** One fund or breadth-universe ticker against its 200 day average: distance, streak of closes, slope, RSI and whether the trend is confirmed. */
  trend(input: TrendInput): TrendOutput;
  /** Current market read: each index fund against its 200 day average, the trading phase, and breadth across the universe. */
  watchlist(): WatchlistOutput;
}

export const market: Market = {
  search: (words) => search(DECLARATIONS, words),
  backtest: (input) => program.tool("backtest", input),
  bars: (input) => program.tool("bars", input),
  calendar: (input) => program.tool("calendar", input),
  day: () => program.tool("day"),
  documents: {
    list: (input) => program.tool("documents", input),
    read: (input) => program.tool("document", input),
  },
  drawings: (input) => program.tool("drawings", input),
  filings: {
    goodwill: (input) => program.tool("get_goodwill", input),
  },
  jobs: {
    list: () => program.tool("jobs"),
    run: (input) => program.tool("run_job", input),
  },
  outcomes: (input) => program.tool("outcomes", input),
  pipeline: (input) => program.tool("pipeline", input),
  portfolio: {
    get_state: (input) => program.tool("get_portfolio_state", input),
    mix: () => program.tool("mix"),
    risk: (input) => program.tool("portfolio_risk", input),
  },
  risk: {
    history: (input) => program.tool("risk", input),
    measure: (input) => program.tool("measure_risk", input),
  },
  series: (input) => program.tool("series", input),
  trend: (input) => program.tool("trend", input),
  watchlist: () => program.tool("watchlist"),
};

// DECLARATIONS holds each tool's declaration by path, as market.search
// returns it.
const DECLARATIONS: Record<string, string> = {
  "backtest": `/** Trades a symphony from 10,000 in cash as Composer does: it reads the symphony on prices at 3:45 PM ET (12:45 on early closes), trades at the close, and rebalances daily or when a fund drifts past the symphony's corridor. Closes are split adjusted, cash dividends are paid in on their ex dates, and the result is scored next to holding one fund over the same sessions. return is the whole run and annual its yearly rate, vol is annualized, max_drawdown the largest fall from a high, worst21 the worst 21 session return, turnover the value traded each year over the average value, in_cash the average fraction held in cash, costs the trading costs paid, spread_costs the part of costs the spreads charged and unquoted the trades with no kept quote, dividends the cash dividends paid in. The digest is the same for the same fills, so two runs can be checked against each other. Pass lines to backtest the symphony with a rule's line moved, such as its 200-day line to 180, next to a run without them, to show what the change would have done. Pass system in place of symphony to backtest a system's TypeScript, which is read and traded the same way. */
market.backtest(input: BacktestInput): BacktestOutput;

interface BacktestInput {
  /** symphony name, as the watchlist lists it */
  symphony?: string;
  /** move rules' lines for this backtest only, to see what a change would have done: each names a rule exactly as the symphony reads it, such as QQQ price > QQQ SMA(200), and the window its line takes, such as 180. The symphony itself does not change */
  lines?: {
    rule: string;
    window: number;
  }[] | null;
  /** caps every fund the symphony holds at this many times its index, 1 or 2, by swapping in the same index's fund: TQQQ becomes QLD at 2 and QQQ at 1. Conditions keep reading the funds they name. Default the symphony as written */
  leverage?: number;
  /** a system's TypeScript, in place of a symphony: export the funds it reads as universe, and optionally its corridor as a fraction, and a default function that takes a step and returns weights by ticker that sum to 1 or less. A step has session and reads close, sma, rsi, cumulativeReturn, maxDrawdown and averageReturn of a ticker over n sessions, and back(n) for an earlier step. @harness/engine also exports equal, weighted, selectTop, selectBottom, curve and series */
  system?: string;
  /** first session to trade */
  from: string;
  /** last session, default the last session the daily bars are complete through (see the pipeline tool) */
  through?: string;
  /** cost of each trade in basis points of its value, default 0 */
  cost_bps?: number;
  /** also charge each trade half its fund's bid ask spread at 3:45 PM that session, from the kept quotes. Trades on sessions with no kept quote count as unquoted */
  spreads?: boolean;
  /** sessions between a target and its fills: 0, the default, trades at the close the target is read at, as Composer does; 1 trades at the next close */
  lag?: number;
  /** fund held over the same sessions to compare with, default QQQ */
  against?: string;
}

interface BacktestOutput {
  symphony: string;
  scores: {
    from: string;
    through: string;
    sessions: number;
    return: number;
    annual: number;
    vol: number;
    max_drawdown: number;
    worst_21: number;
    turnover: number;
    in_cash: number;
    costs: string;
    spread_costs: string;
    unquoted: number;
    dividends: string;
    trades: number;
    years: {
      year: number;
      return: number;
    }[] | null;
  };
  against: string;
  held: {
    from: string;
    through: string;
    sessions: number;
    return: number;
    annual: number;
    vol: number;
    max_drawdown: number;
    worst_21: number;
    turnover: number;
    in_cash: number;
    costs: string;
    spread_costs: string;
    unquoted: number;
    dividends: string;
    trades: number;
    years: {
      year: number;
      return: number;
    }[] | null;
  };
  digest: string;
}
`,
  "bars": `/** Cached bars for a fund or breadth-universe ticker, oldest first. Daily transforms use daily closes. Use 15m for intraday closes. */
market.bars(input: BarsInput): BarsOutput;

interface BarsInput {
  /** exact fund or breadth-universe ticker */
  ticker: string;
  /** 1d or 15m, default 1d */
  timeframe?: string;
  /** most recent bars to return, default 50 */
  limit?: number;
  /** ordered operations on observed closes */
  transforms?: {
    /** sma, sma_distance (value/average minus one), lag, or delta (value minus lagged value) */
    op: string;
    /** positive number of observations */
    window: number;
  }[] | null;
}

interface BarsOutput {
  bars: {
    start: string;
    open: string;
    high: string;
    low: string;
    close: string;
    volume: string;
  }[] | null;
  /** one value per returned bar; null for an incomplete or undefined calculation */
  values?: (string | null)[] | null;
  /** included when the cache has too few bars for even one result */
  warmup?: {
    available: number;
    /** bars needed for the first fully warmed result */
    required: number;
  } | null;
}
`,
  "calendar": `/** Dated events from today on, in date order, as listed now: FOMC decisions at 2:00 PM New York time, data releases at 8:30 AM (subject is cpi, jobs, gdp or pce), and earnings reports of the tracked companies (subject is the ticker; detail names the quarter and whether before the open or after the close). */
market.calendar(input?: CalendarInput): CalendarOutput;

interface CalendarInput {
  /** days ahead to list, from today; default 60 */
  days?: number;
}

interface CalendarOutput {
  events: {
    kind: string;
    subject: string;
    at: string;
    detail?: string;
    seen: string;
    gone?: string | null;
  }[] | null;
}
`,
  "day": `/** Your trading day as code reads it now, each item with a key: each symphony's holdings (holds is what it would take if it decided at this read, held is what it took at the last close and holds until the next close, since trades happen only at the close), the checks that stand differently than at the last close (changed), the conditions that could switch at the next close (near, likeliest first), funds against their 200 day line, moves outside the regular session worth a look, option levels the price sits close to, events ahead, your mix and the reads that failed (missing). Moves and distances are fractions; a trigger's move is in percent. */
market.day(): DayOutput;

interface DayOutput {
  date: string;
  as_of: string;
  phase: string;
  symphonies: {
    id: string;
    name: string;
    as_of?: string;
    holds: Record<string, number>;
    held: Record<string, number>;
  }[] | null;
  changed: {
    key: string;
    symphony: string;
    rule: string;
    path: string[] | null;
    holds: boolean;
    gap: number;
    share: number;
    now: Record<string, number>;
    flip: Record<string, number>;
    trigger: {
      ticker: string;
      close: number;
      move: number;
      odds: number;
    } | null;
    run: number;
    seen: number;
    spells: number;
    lasted: number | null;
    after_5d: number | null;
  }[] | null;
  near: {
    key: string;
    symphony: string;
    rule: string;
    checks: string[] | null;
    share: number;
    now: Record<string, number>;
    flip: Record<string, number>;
    trigger: {
      ticker: string;
      close: number;
      move: number;
      odds: number;
    };
  }[] | null;
  funds: {
    key: string;
    ticker: string;
    price: number;
    average: number;
    distance: number;
    streak: number;
    rsi: number;
    near: boolean;
  }[] | null;
  moves: {
    key: string;
    ticker: string;
    window: string;
    change: number;
    rel_volume: number | null;
  }[] | null;
  levels: {
    key: string;
    ticker: string;
    kind: string;
    level: number;
    spot: number;
    distance: number;
    net_gamma: number;
  }[] | null;
  events: {
    key: string;
    kind: string;
    at: string;
    subject: string | null;
    detail: string | null;
  }[] | null;
  exposure: {
    shares: Record<string, number>;
    funds: {
      ticker: string;
      share: number;
      leverage: number;
    }[] | null;
    net: number;
    vol: number | null;
    var_1d: number | null;
    cvar_1d: number | null;
  } | null;
  missing: {
    input: string;
    error: string;
  }[] | null;
}
`,
  "documents.list": `/** Published documents glud keeps, newest first. fed_release is the Fed's monetary policy press releases: FOMC statements and minutes. sec_filing is the EDGAR quarterly reports and notices of the tracked issuers, by CIK. earnings_release is the results press release each tracked company files when it reports a quarter, by ticker. */
market.documents.list(input: DocumentsListInput): DocumentsListOutput;

interface DocumentsListInput {
  /** document kind: fed_release, sec_filing or earnings_release */
  kind: string;
  /** only documents published on or after this date in New York */
  since?: string;
}

interface DocumentsListOutput {
  documents: {
    kind: string;
    subject: string;
    url: string;
    title: string;
    published: string;
    key: string;
    seen: string;
    checksum?: string;
  }[] | null;
}
`,
  "documents.read": `/** One document the documents tool listed, by its key. A fed_release comes as its reading: title and paragraphs in order, and for an FOMC statement also its vote (for, against), decision (raise, maintain or lower), change in percentage points, target range (lower, upper, in percent) and dissents (name, preferred), and for FOMC minutes also minutes: the minutes themselves by section (heading, paragraphs), such as Staff Economic Outlook, the policymakers' discussion and Committee Policy Actions. An earnings_release comes as its reading: paragraphs in order, then tables as rows of cells, such as the income statement, and where it reports revenue, net_income and diluted_eps: each the table and row, its label and its cells as written in column order (null when no table row reports it). A 10-Q sec_filing comes as its reading: its items, each with part, item, title, paragraphs and tables, such as part I item 2, management's discussion and analysis. Other documents, those kept before readings, and readings over about 25,000 words come as plain text, cut at about 25,000 words. */
market.documents.read(input: DocumentsReadInput): DocumentsReadOutput;

interface DocumentsReadInput {
  /** the key of a document the documents tool listed */
  key: string;
}

interface DocumentsReadOutput {
  reading?: unknown;
  text?: string;
}
`,
  "drawings": `/** The lines you drew on your charts in glud.app, by ticker: horizontal lines at a price, the levels you watch, and trend lines from one session and price to another. Charts with no drawings are left out. */
market.drawings(input?: DrawingsInput): DrawingsOutput;

interface DrawingsInput {
  /** one ticker's chart, every chart with drawings when empty */
  ticker?: string;
}

interface DrawingsOutput {
  charts: {
    ticker: string;
    drawings: {
      /** the drawing's id, unique on its chart */
      id: string;
      /** trend or horizontal */
      kind: string;
      /** a trend line's first point */
      from?: {
        time: string;
        price: string;
      } | null;
      /** a trend line's second point */
      to?: {
        time: string;
        price: string;
      } | null;
      /** a horizontal line's price */
      price?: string | null;
    }[] | null;
    updated_at: string;
  }[] | null;
}
`,
  "filings.goodwill": `/** Consolidated goodwill and supporting EDGAR evidence as of a cutoff. */
market.filings.goodwill(input: FilingsGoodwillInput): FilingsGoodwillOutput;

interface FilingsGoodwillInput {
  /** SEC CIK as a ten-digit string */
  cik: string;
  /** affected quarter end */
  quarter_end: string;
  /** glud publication cutoff as an RFC 3339 timestamp */
  known_at: string;
}

interface FilingsGoodwillOutput {
  status: string;
  value?: {
    amount?: {
      amount: string;
      currency: string;
    };
    source?: {
      url: string;
      xml_id: string;
    } | null;
    evidence?: {
      url: string;
      section: string;
      text: string;
    } | null;
  } | null;
}
`,
  "jobs.list": `/** Each of glud's jobs: its state (never_ran, waiting, running, stalled, interrupted, succeeded or failed), the job it waits for, how far its latest run got (steps of total, the step it reached), its last error and failures in a row, and when it runs next. */
market.jobs.list(): JobsListOutput;

interface JobsListOutput {
  jobs: {
    name: string;
    through?: string;
    started?: string;
    finished?: string;
    error?: string;
    failures?: number;
    days?: {
      from?: string;
      through?: string;
    };
    reached?: string;
    steps?: number;
    total?: number;
    beat?: string;
    state: string;
    waiting_for?: string;
    next?: string | null;
  }[] | null;
}
`,
  "jobs.run": `/** Starts one of glud's jobs and returns at once. Without days a run picks up where the job left off. With from and through it reads those days again, as for a backfill. The jobs tool shows the run until it ends. */
market.jobs.run(input: JobsRunInput): JobsRunOutput;

interface JobsRunInput {
  /** the job to run, as the jobs tool names it */
  name: string;
  /** first day to read again, YYYY-MM-DD, with through */
  from?: string;
  /** last day to read again, YYYY-MM-DD, with from */
  through?: string;
  /** a key for this one start: a retry with the same key returns the run it started */
  key?: string;
}

interface JobsRunOutput {
  name: string;
  key?: string;
  from?: string;
  through?: string;
  at: string;
}
`,
  "outcomes": `/** What followed a symphony's check at every past session since all its funds traded, or a fund against its 200 day average at every session since 2003: the percent return of what the check's branch held, or of the measured fund, over each horizon after each session picked. With fund and move, the sessions picked (switched) are those the fund, or moved such as I:VIX since 1990, moved at least min percent from the close before: on a gap the close before it, on a day move that close. With fund and event, the sessions picked (switched) are the closes before each FOMC decision, data release or earnings report since the calendar lists them, measured on the fund, so 1 session holds the event's own reaction. Pick the sessions by how it stood (state same or other), whether it had just switched or crossed, and how close to its line it sat (near: as close as now, or max_gap). Each spread has the count of sessions with that many sessions closed after them, the quantiles asked for, the mean, gains, the share above zero, and reverted, the share that had switched back within the horizon. basis open measures from the next session's open to each open after, the first price a decision at the close can trade at, where close measures close to close. baseline is the whole symphony, or the measured fund, at every session in the same days, to compare with. state and gap are how it stands now. */
market.outcomes(input?: OutcomesInput): OutcomesOutput;

interface OutcomesInput {
  /** symphony name or ID, as the watchlist lists it; pass a symphony or a fund */
  symphony?: string;
  /** a check's ID from the watchlist, or its key from the day such as check/kmlm/1a2b3c4d5e; empty reads the whole symphony */
  check?: string;
  /** a tracked fund, in place of a symphony: its close against its 200 day average at every session since 2003 */
  fund?: string;
  /** with fund: the tracked fund whose return is measured, such as TQQQ after QQQ's line, default the fund itself */
  measure?: string;
  /** with fund: read the closes before each event of this calendar subject in place of the fund's line, measured on the fund: fed for FOMC decisions, cpi, jobs, gdp or pce for data releases, a tracked company's ticker for its earnings */
  event?: string;
  /** with fund: read the sessions a ticker moved at least min percent from the close before, measured on the fund: gap for the open, the move before the session trades, or day for the close */
  move?: string;
  /** with move: whose move picks the sessions, a tracked fund or I:VIX, default the fund itself */
  moved?: string;
  /** with move: the least move in percent, a rise when above zero such as 20 for VIX up 20%, a fall when below such as -2 */
  min?: number;
  /** same: only sessions it stood as it stands now; other: only sessions it stood otherwise; empty: every session */
  state?: string;
  /** only the first session of each spell, when it had just switched or crossed */
  switched?: boolean;
  /** only sessions at most this far from the line: percent for a price or a fund, points for RSI and returns */
  max_gap?: number | null;
  /** only sessions at most as far from the line as it sits now, in place of max_gap */
  near?: boolean;
  /** first session, default the earliest kept: the first session all a symphony's funds traded, 2003 for a fund */
  from?: string;
  /** last session, default the latest */
  through?: string;
  /** sessions after each session to measure over, from 1 to 60, default 1, 5, 20 and 60 */
  horizons?: number[] | null;
  /** quantiles from 0 to 1, default 0.1, 0.5 and 0.9 */
  quantiles?: number[] | null;
  /** close: returns from the session's close to each close after, the default; open: from the next session's open to each open after, the price a decision at the close can first trade at */
  basis?: string;
  /** also return each session picked, with its spell and its return over every session after, up to 60 */
  outcomes?: boolean;
}

interface OutcomesOutput {
  symphony?: string;
  check?: string;
  ticker?: string;
  measure?: string;
  event?: string;
  move?: {
    ticker: string;
    kind: string;
    min: number;
  } | null;
  rule?: string;
  basis: string;
  state: string;
  gap: number;
  quantiles: number[] | null;
  spreads: {
    sessions: number;
    count: number;
    quantiles: number[] | null;
    mean: number;
    gains: number;
    reverted: number;
  }[] | null;
  holds?: {
    sessions: number;
    count: number;
    quantiles: number[] | null;
    mean: number;
    gains: number;
    reverted: number;
  }[] | null;
  baseline: {
    sessions: number;
    count: number;
    quantiles: number[] | null;
    mean: number;
    gains: number;
    reverted: number;
  }[] | null;
  outcomes?: {
    session: string;
    stands: boolean;
    switched: boolean;
    gap: number;
    spell: number;
    open: boolean;
    holdings: Record<string, string>;
    returns: number[] | null;
    hold_returns?: number[] | null;
  }[] | null;
}
`,
  "pipeline": `/** How glud's datasets stand: bars (daily bars from the vendor), closes (published from bars), risk (each symphony's risk at each close), blocks (quarter files), trade-prices (each symphony fund's 3:45 PM price, for backtests), trade-quotes (each symphony fund's last bid and ask at 3:45 PM, for spread costs) and agent-days (the market agent's read after each close). complete_through is the last session before the first one not built, so readings past it are missing data. partitions lists only the sessions in the range that are not current, with their state: stale (rebuilding after an input changed), blocked (waiting on an input), pending (before it is expected), due, late (still missing from the vendor) or failing (with its error). current counts the sessions in the range that are current. The range is the last 7 days unless from and through are given. */
market.pipeline(input?: PipelineInput): PipelineOutput;

interface PipelineInput {
  /** first day of the range, YYYY-MM-DD */
  from?: string;
  /** last day of the range, YYYY-MM-DD */
  through?: string;
}

interface PipelineOutput {
  datasets: {
    dataset: string;
    inputs: string[] | null;
    complete_through?: string;
    current: number;
    partitions: {
      dataset: string;
      day: string;
      version?: string;
      input_digest?: string;
      updated_at?: string;
      requested_at?: string;
      error?: string;
      attempts?: number;
      retry_at?: string;
      late_at?: string;
      state: string;
    }[] | null;
  }[] | null;
}
`,
  "portfolio.get_state": `/** Read account state and available valuation at the supplied economic and knowledge cutoffs (RFC 3339). */
market.portfolio.get_state(input: PortfolioGetStateInput): PortfolioGetStateOutput;

interface PortfolioGetStateInput {
  portfolio_id: string;
  effective_at: string;
  known_at: string;
  snapshot_id?: string;
}

interface PortfolioGetStateOutput {
  revision: number;
  accepted_at: string;
  effective_at: string;
  known_at: string;
  accounts: Record<string, {
    details?: {
      name: string;
      broker?: string;
      broker_account?: string;
      is_retirement?: boolean;
    };
    currency?: string;
    book_cash: Record<string, string>;
    positions: Record<string, string>;
    options?: Record<string, {
      underlying: string;
      type: string;
      strike: string;
      expiry: string;
      multiplier: string;
    }>;
    lots: {
      source_id: string;
      source_record_id: string;
      instrument_id: string;
      option?: {
        underlying: string;
        type: string;
        strike: string;
        expiry: string;
        multiplier: string;
      } | null;
      currency: string;
      quantity: string;
      total_basis?: string | null;
      acquired_at: string;
      is_opening?: boolean;
    }[] | null;
    closed_lots: {
      source_id: string;
      source_record_id: string;
      instrument_id: string;
      option?: {
        underlying: string;
        type: string;
        strike: string;
        expiry: string;
        multiplier: string;
      } | null;
      currency: string;
      quantity: string;
      total_basis?: string | null;
      acquired_at: string;
      is_opening?: boolean;
      closed_at: string;
      closed_by: string;
      proceeds: string;
      gain?: string | null;
    }[] | null;
    reconciliation: string;
  } | null>;
  valuation?: {
    as_of: string;
    accepted_at: string;
    snapshot_id: string;
    currency: string;
    total?: string | null;
    missing?: string[] | null;
    closes?: Record<string, string>;
  } | null;
}
`,
  "portfolio.mix": `/** Your symphonies held together at the amounts you put in each, or split evenly when none are set: each symphony's share, the funds held across them largest first with their leverage, exposure in units of 1x (net takes inverse funds off, gross adds every fund, and indexes splits both by the index each fund tracks), and the risk of holding the mix unchanged at the latest close. A mix not read since the close comes back at once with measuring true and no risk yet; the risk is there a minute later. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
market.portfolio.mix(): PortfolioMixOutput;

interface PortfolioMixOutput {
  as_of?: string;
  total: string;
  symphonies: {
    id: string;
    name: string;
    amount: string;
    share: string;
    holdings?: Record<string, string>;
    error?: string;
  }[] | null;
  funds: {
    ticker: string;
    weight: string;
    leverage: string;
  }[] | null;
  exposure: string;
  gross: string;
  indexes: {
    index: string;
    net: string;
    gross: string;
  }[] | null;
  risk?: {
    symphony?: string;
    session: string;
    known_at: string;
    holdings: Record<string, string>;
    vol: number;
    tails: {
      sessions: number;
      var: number;
      cvar: number;
    }[] | null;
    history: number;
  } | null;
  risk_error?: string;
  measuring?: boolean;
}
`,
  "portfolio.risk": `/** Your broker accounts together as they stand at the latest close: total and cash, the funds held as fractions of the total with their leverage, exposure to each index in units of 1x (net takes inverse funds off, gross adds every fund, a stock is its own index), and the risk of holding them unchanged. performance has the value at each close since the accounts' history starts, a unit value that deposits and withdrawals leave alone, the return and the drop from the peak (drawdown now, max_drawdown the deepest) as fractions. Options and short positions are listed in unmeasured and left out of weights, exposure and risk. A reading not made since the close comes back with measuring true and no risk yet; the risk is there a minute later. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
market.portfolio.risk(input?: PortfolioRiskInput): PortfolioRiskOutput;

interface PortfolioRiskInput {
  /** the portfolio, main when left out */
  portfolio_id?: string;
  /** how many of the latest valued closes to list, 21 when left out */
  sessions?: number;
}

interface PortfolioRiskOutput {
  as_of?: string;
  total: string;
  cash: string;
  funds: {
    ticker: string;
    weight: string;
    leverage: string;
  }[] | null;
  unmeasured: string[] | null;
  exposure: {
    net: string;
    gross: string;
    indexes: {
      index: string;
      net: string;
      gross: string;
    }[] | null;
  };
  performance: {
    values: {
      session: string;
      value: string;
      flow: string;
      unit_value: string;
    }[] | null;
    return: string;
    drawdown: string;
    max_drawdown: string;
    peak_at?: string;
    skipped_sessions: number;
  };
  risk?: {
    symphony?: string;
    session: string;
    known_at: string;
    holdings: Record<string, string>;
    vol: number;
    tails: {
      sessions: number;
      var: number;
      cvar: number;
    }[] | null;
    history: number;
  } | null;
  risk_error?: string;
  measuring?: boolean;
}
`,
  "risk.history": `/** The risk of a symphony's holdings at each close, newest first, measured after the close. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
market.risk.history(input: RiskHistoryInput): RiskHistoryOutput;

interface RiskHistoryInput {
  /** symphony name, as the watchlist lists it */
  symphony: string;
  /** sessions to read, newest first, from 1 to 60, default 1 */
  days?: number;
}

interface RiskHistoryOutput {
  readings: {
    symphony?: string;
    session: string;
    known_at: string;
    holdings: Record<string, string>;
    vol: number;
    tails: {
      sessions: number;
      var: number;
      cvar: number;
    }[] | null;
    history: number;
  }[] | null;
}
`,
  "risk.measure": `/** The risk of any mix of funds at a close, such as a planned move to cash or a portfolio's holdings. vol is annualized volatility from an exponentially weighted covariance of daily total returns (20 session half-life). tails are losses with the holdings left unchanged for 1, 5 and 21 sessions, from 1,000 paths of 20 session blocks drawn from the last 1,260 sessions, or from history sessions since the youngest fund started trading (at least 252): var is the 95% value at risk and cvar the average loss beyond it. Losses are fractions of the portfolio, negative for a gain, and cash earns nothing. */
market.risk.measure(input: RiskMeasureInput): RiskMeasureOutput;

interface RiskMeasureInput {
  /** fraction of the portfolio in each fund by ticker, such as {"TQQQ": "0.6"}; at most 1 in all, the rest is cash */
  holdings: Record<string, string>;
  /** session, default the latest close; a past session is measured with the splits, dividends and bars known now */
  as_of?: string;
}

interface RiskMeasureOutput {
  symphony?: string;
  session: string;
  known_at: string;
  holdings: Record<string, string>;
  vol: number;
  tails: {
    sessions: number;
    var: number;
    cvar: number;
  }[] | null;
  history: number;
}
`,
  "series": `/** One period of a FRED series, as available in ALFRED on a date. */
market.series(input: SeriesInput): SeriesOutput;

interface SeriesInput {
  /** FRED series id, one of those the tool lists */
  series: string;
  /** first day of the period: the day, the month's first day, or January 1 of a year */
  period: string;
  /** inclusive ALFRED vintage cutoff */
  as_of: string;
}

interface SeriesOutput {
  status: string;
  value?: {
    series: string;
    period: string;
    valid_from: string;
    valid_through?: string;
    value?: string | null;
  } | null;
}
`,
  "trend": `/** One fund or breadth-universe ticker against its 200 day average: distance, streak of closes, slope, RSI and whether the trend is confirmed. */
market.trend(input: TrendInput): TrendOutput;

interface TrendInput {
  /** exact fund or breadth-universe ticker */
  ticker: string;
}

interface TrendOutput {
  ticker: string;
  as_of: string;
  price: string;
  average: string;
  distance: number;
  streak: number;
  slope: number;
  rsi: number;
  state: string;
}
`,
  "watchlist": `/** Current market read: each index fund against its 200 day average, the trading phase, and breadth across the universe. */
market.watchlist(): WatchlistOutput;

interface WatchlistOutput {
  as_of: string;
  phase: string;
  funds: {
    ticker: string;
    as_of: string;
    price: string;
    average: string;
    distance: number;
    streak: number;
    slope: number;
    rsi: number;
    state: string;
  }[] | null;
  gauges: {
    ticker: string;
    contract?: string;
    price: string;
    prev_close: string;
    change: number;
    as_of: string;
  }[] | null;
  extended: {
    ticker: string;
    after_hours?: {
      date: string;
      prev_close: string;
      price: string;
      change: number;
      volume: string;
      rel_volume: number;
      as_of: string;
    };
    night?: {
      date: string;
      prev_close: string;
      price: string;
      change: number;
      volume: string;
      rel_volume: number;
      as_of: string;
    };
    pre_market?: {
      date: string;
      prev_close: string;
      price: string;
      change: number;
      volume: string;
      rel_volume: number;
      as_of: string;
    };
  }[] | null;
  options: {
    underlying: string;
    spot: string;
    as_of: string;
    call_wall?: string;
    put_wall?: string;
    put_call_oi: number;
    net_gamma: number;
    gamma_strike?: string;
  }[] | null;
  breadth: {
    above: number;
    total: number;
    share: number;
  };
  closures: {
    date: string;
    name: string;
    early_close?: string;
  }[] | null;
  symphonies: {
    id: string;
    name: string;
    as_of?: string;
    holdings?: Record<string, string>;
    held?: Record<string, string>;
    checks: {
      id: string;
      path: string;
      rule: string;
      left: number;
      right: number;
      holds: boolean;
      gap: number;
      weight: string;
      now: Record<string, string>;
      flip: Record<string, string>;
      seen: number;
      run: number;
      rank?: number | null;
      trigger?: {
        ticker: string;
        close: number;
        move: number;
        odds: number;
      } | null;
      spells: number;
      lasted?: number;
      after_5d?: number | null;
    }[] | null;
    near?: {
      id: string;
      rule: string;
      paths: string[] | null;
      checks: string[] | null;
      trigger: {
        ticker: string;
        close: number;
        move: number;
        odds: number;
      };
      weight: string;
      now: Record<string, string>;
      flip: Record<string, string>;
    }[] | null;
    sessions?: number;
    error?: string;
  }[] | null;
}
`,
};

function search(declarations: Record<string, string>, words: string): string {
  const terms = words.toLowerCase().split(/[^a-z0-9]+/).filter((w) => w.length > 1);
  const ranked = Object.entries(declarations)
    .map(([path, text]) => {
      const names = path.toLowerCase().split(/[._]/);
      const body = text.toLowerCase();
      const score = terms.reduce((sum, w) => sum + (names.includes(w) ? 3 : body.includes(w) ? 1 : 0), 0);
      return { path, text, score };
    })
    .filter((t) => t.score > 0)
    .sort((a, b) => b.score - a.score || (a.path < b.path ? -1 : 1));
  if (ranked.length === 0) {
    return "No tool matches " + JSON.stringify(words) + ". The tools: " + Object.keys(declarations).join(", ");
  }
  const best = ranked[0].score;
  return ranked
    .filter((t) => t.score * 2 >= best)
    .slice(0, 3)
    .map((t) => t.text)
    .join("\n");
}

export interface BacktestInput {
  /** symphony name, as the watchlist lists it */
  symphony?: string;
  /** move rules' lines for this backtest only, to see what a change would have done: each names a rule exactly as the symphony reads it, such as QQQ price > QQQ SMA(200), and the window its line takes, such as 180. The symphony itself does not change */
  lines?: {
    rule: string;
    window: number;
  }[] | null;
  /** caps every fund the symphony holds at this many times its index, 1 or 2, by swapping in the same index's fund: TQQQ becomes QLD at 2 and QQQ at 1. Conditions keep reading the funds they name. Default the symphony as written */
  leverage?: number;
  /** a system's TypeScript, in place of a symphony: export the funds it reads as universe, and optionally its corridor as a fraction, and a default function that takes a step and returns weights by ticker that sum to 1 or less. A step has session and reads close, sma, rsi, cumulativeReturn, maxDrawdown and averageReturn of a ticker over n sessions, and back(n) for an earlier step. @harness/engine also exports equal, weighted, selectTop, selectBottom, curve and series */
  system?: string;
  /** first session to trade */
  from: string;
  /** last session, default the last session the daily bars are complete through (see the pipeline tool) */
  through?: string;
  /** cost of each trade in basis points of its value, default 0 */
  cost_bps?: number;
  /** also charge each trade half its fund's bid ask spread at 3:45 PM that session, from the kept quotes. Trades on sessions with no kept quote count as unquoted */
  spreads?: boolean;
  /** sessions between a target and its fills: 0, the default, trades at the close the target is read at, as Composer does; 1 trades at the next close */
  lag?: number;
  /** fund held over the same sessions to compare with, default QQQ */
  against?: string;
}

export interface BacktestOutput {
  symphony: string;
  scores: {
    from: string;
    through: string;
    sessions: number;
    return: number;
    annual: number;
    vol: number;
    max_drawdown: number;
    worst_21: number;
    turnover: number;
    in_cash: number;
    costs: string;
    spread_costs: string;
    unquoted: number;
    dividends: string;
    trades: number;
    years: {
      year: number;
      return: number;
    }[] | null;
  };
  against: string;
  held: {
    from: string;
    through: string;
    sessions: number;
    return: number;
    annual: number;
    vol: number;
    max_drawdown: number;
    worst_21: number;
    turnover: number;
    in_cash: number;
    costs: string;
    spread_costs: string;
    unquoted: number;
    dividends: string;
    trades: number;
    years: {
      year: number;
      return: number;
    }[] | null;
  };
  digest: string;
}

export interface BarsInput {
  /** exact fund or breadth-universe ticker */
  ticker: string;
  /** 1d or 15m, default 1d */
  timeframe?: string;
  /** most recent bars to return, default 50 */
  limit?: number;
  /** ordered operations on observed closes */
  transforms?: {
    /** sma, sma_distance (value/average minus one), lag, or delta (value minus lagged value) */
    op: string;
    /** positive number of observations */
    window: number;
  }[] | null;
}

export interface BarsOutput {
  bars: {
    start: string;
    open: string;
    high: string;
    low: string;
    close: string;
    volume: string;
  }[] | null;
  /** one value per returned bar; null for an incomplete or undefined calculation */
  values?: (string | null)[] | null;
  /** included when the cache has too few bars for even one result */
  warmup?: {
    available: number;
    /** bars needed for the first fully warmed result */
    required: number;
  } | null;
}

export interface CalendarInput {
  /** days ahead to list, from today; default 60 */
  days?: number;
}

export interface CalendarOutput {
  events: {
    kind: string;
    subject: string;
    at: string;
    detail?: string;
    seen: string;
    gone?: string | null;
  }[] | null;
}

export interface DayOutput {
  date: string;
  as_of: string;
  phase: string;
  symphonies: {
    id: string;
    name: string;
    as_of?: string;
    holds: Record<string, number>;
    held: Record<string, number>;
  }[] | null;
  changed: {
    key: string;
    symphony: string;
    rule: string;
    path: string[] | null;
    holds: boolean;
    gap: number;
    share: number;
    now: Record<string, number>;
    flip: Record<string, number>;
    trigger: {
      ticker: string;
      close: number;
      move: number;
      odds: number;
    } | null;
    run: number;
    seen: number;
    spells: number;
    lasted: number | null;
    after_5d: number | null;
  }[] | null;
  near: {
    key: string;
    symphony: string;
    rule: string;
    checks: string[] | null;
    share: number;
    now: Record<string, number>;
    flip: Record<string, number>;
    trigger: {
      ticker: string;
      close: number;
      move: number;
      odds: number;
    };
  }[] | null;
  funds: {
    key: string;
    ticker: string;
    price: number;
    average: number;
    distance: number;
    streak: number;
    rsi: number;
    near: boolean;
  }[] | null;
  moves: {
    key: string;
    ticker: string;
    window: string;
    change: number;
    rel_volume: number | null;
  }[] | null;
  levels: {
    key: string;
    ticker: string;
    kind: string;
    level: number;
    spot: number;
    distance: number;
    net_gamma: number;
  }[] | null;
  events: {
    key: string;
    kind: string;
    at: string;
    subject: string | null;
    detail: string | null;
  }[] | null;
  exposure: {
    shares: Record<string, number>;
    funds: {
      ticker: string;
      share: number;
      leverage: number;
    }[] | null;
    net: number;
    vol: number | null;
    var_1d: number | null;
    cvar_1d: number | null;
  } | null;
  missing: {
    input: string;
    error: string;
  }[] | null;
}

export interface DocumentsListInput {
  /** document kind: fed_release, sec_filing or earnings_release */
  kind: string;
  /** only documents published on or after this date in New York */
  since?: string;
}

export interface DocumentsListOutput {
  documents: {
    kind: string;
    subject: string;
    url: string;
    title: string;
    published: string;
    key: string;
    seen: string;
    checksum?: string;
  }[] | null;
}

export interface DocumentsReadInput {
  /** the key of a document the documents tool listed */
  key: string;
}

export interface DocumentsReadOutput {
  reading?: unknown;
  text?: string;
}

export interface DrawingsInput {
  /** one ticker's chart, every chart with drawings when empty */
  ticker?: string;
}

export interface DrawingsOutput {
  charts: {
    ticker: string;
    drawings: {
      /** the drawing's id, unique on its chart */
      id: string;
      /** trend or horizontal */
      kind: string;
      /** a trend line's first point */
      from?: {
        time: string;
        price: string;
      } | null;
      /** a trend line's second point */
      to?: {
        time: string;
        price: string;
      } | null;
      /** a horizontal line's price */
      price?: string | null;
    }[] | null;
    updated_at: string;
  }[] | null;
}

export interface FilingsGoodwillInput {
  /** SEC CIK as a ten-digit string */
  cik: string;
  /** affected quarter end */
  quarter_end: string;
  /** glud publication cutoff as an RFC 3339 timestamp */
  known_at: string;
}

export interface FilingsGoodwillOutput {
  status: string;
  value?: {
    amount?: {
      amount: string;
      currency: string;
    };
    source?: {
      url: string;
      xml_id: string;
    } | null;
    evidence?: {
      url: string;
      section: string;
      text: string;
    } | null;
  } | null;
}

export interface JobsListOutput {
  jobs: {
    name: string;
    through?: string;
    started?: string;
    finished?: string;
    error?: string;
    failures?: number;
    days?: {
      from?: string;
      through?: string;
    };
    reached?: string;
    steps?: number;
    total?: number;
    beat?: string;
    state: string;
    waiting_for?: string;
    next?: string | null;
  }[] | null;
}

export interface JobsRunInput {
  /** the job to run, as the jobs tool names it */
  name: string;
  /** first day to read again, YYYY-MM-DD, with through */
  from?: string;
  /** last day to read again, YYYY-MM-DD, with from */
  through?: string;
  /** a key for this one start: a retry with the same key returns the run it started */
  key?: string;
}

export interface JobsRunOutput {
  name: string;
  key?: string;
  from?: string;
  through?: string;
  at: string;
}

export interface OutcomesInput {
  /** symphony name or ID, as the watchlist lists it; pass a symphony or a fund */
  symphony?: string;
  /** a check's ID from the watchlist, or its key from the day such as check/kmlm/1a2b3c4d5e; empty reads the whole symphony */
  check?: string;
  /** a tracked fund, in place of a symphony: its close against its 200 day average at every session since 2003 */
  fund?: string;
  /** with fund: the tracked fund whose return is measured, such as TQQQ after QQQ's line, default the fund itself */
  measure?: string;
  /** with fund: read the closes before each event of this calendar subject in place of the fund's line, measured on the fund: fed for FOMC decisions, cpi, jobs, gdp or pce for data releases, a tracked company's ticker for its earnings */
  event?: string;
  /** with fund: read the sessions a ticker moved at least min percent from the close before, measured on the fund: gap for the open, the move before the session trades, or day for the close */
  move?: string;
  /** with move: whose move picks the sessions, a tracked fund or I:VIX, default the fund itself */
  moved?: string;
  /** with move: the least move in percent, a rise when above zero such as 20 for VIX up 20%, a fall when below such as -2 */
  min?: number;
  /** same: only sessions it stood as it stands now; other: only sessions it stood otherwise; empty: every session */
  state?: string;
  /** only the first session of each spell, when it had just switched or crossed */
  switched?: boolean;
  /** only sessions at most this far from the line: percent for a price or a fund, points for RSI and returns */
  max_gap?: number | null;
  /** only sessions at most as far from the line as it sits now, in place of max_gap */
  near?: boolean;
  /** first session, default the earliest kept: the first session all a symphony's funds traded, 2003 for a fund */
  from?: string;
  /** last session, default the latest */
  through?: string;
  /** sessions after each session to measure over, from 1 to 60, default 1, 5, 20 and 60 */
  horizons?: number[] | null;
  /** quantiles from 0 to 1, default 0.1, 0.5 and 0.9 */
  quantiles?: number[] | null;
  /** close: returns from the session's close to each close after, the default; open: from the next session's open to each open after, the price a decision at the close can first trade at */
  basis?: string;
  /** also return each session picked, with its spell and its return over every session after, up to 60 */
  outcomes?: boolean;
}

export interface OutcomesOutput {
  symphony?: string;
  check?: string;
  ticker?: string;
  measure?: string;
  event?: string;
  move?: {
    ticker: string;
    kind: string;
    min: number;
  } | null;
  rule?: string;
  basis: string;
  state: string;
  gap: number;
  quantiles: number[] | null;
  spreads: {
    sessions: number;
    count: number;
    quantiles: number[] | null;
    mean: number;
    gains: number;
    reverted: number;
  }[] | null;
  holds?: {
    sessions: number;
    count: number;
    quantiles: number[] | null;
    mean: number;
    gains: number;
    reverted: number;
  }[] | null;
  baseline: {
    sessions: number;
    count: number;
    quantiles: number[] | null;
    mean: number;
    gains: number;
    reverted: number;
  }[] | null;
  outcomes?: {
    session: string;
    stands: boolean;
    switched: boolean;
    gap: number;
    spell: number;
    open: boolean;
    holdings: Record<string, string>;
    returns: number[] | null;
    hold_returns?: number[] | null;
  }[] | null;
}

export interface PipelineInput {
  /** first day of the range, YYYY-MM-DD */
  from?: string;
  /** last day of the range, YYYY-MM-DD */
  through?: string;
}

export interface PipelineOutput {
  datasets: {
    dataset: string;
    inputs: string[] | null;
    complete_through?: string;
    current: number;
    partitions: {
      dataset: string;
      day: string;
      version?: string;
      input_digest?: string;
      updated_at?: string;
      requested_at?: string;
      error?: string;
      attempts?: number;
      retry_at?: string;
      late_at?: string;
      state: string;
    }[] | null;
  }[] | null;
}

export interface PortfolioGetStateInput {
  portfolio_id: string;
  effective_at: string;
  known_at: string;
  snapshot_id?: string;
}

export interface PortfolioGetStateOutput {
  revision: number;
  accepted_at: string;
  effective_at: string;
  known_at: string;
  accounts: Record<string, {
    details?: {
      name: string;
      broker?: string;
      broker_account?: string;
      is_retirement?: boolean;
    };
    currency?: string;
    book_cash: Record<string, string>;
    positions: Record<string, string>;
    options?: Record<string, {
      underlying: string;
      type: string;
      strike: string;
      expiry: string;
      multiplier: string;
    }>;
    lots: {
      source_id: string;
      source_record_id: string;
      instrument_id: string;
      option?: {
        underlying: string;
        type: string;
        strike: string;
        expiry: string;
        multiplier: string;
      } | null;
      currency: string;
      quantity: string;
      total_basis?: string | null;
      acquired_at: string;
      is_opening?: boolean;
    }[] | null;
    closed_lots: {
      source_id: string;
      source_record_id: string;
      instrument_id: string;
      option?: {
        underlying: string;
        type: string;
        strike: string;
        expiry: string;
        multiplier: string;
      } | null;
      currency: string;
      quantity: string;
      total_basis?: string | null;
      acquired_at: string;
      is_opening?: boolean;
      closed_at: string;
      closed_by: string;
      proceeds: string;
      gain?: string | null;
    }[] | null;
    reconciliation: string;
  } | null>;
  valuation?: {
    as_of: string;
    accepted_at: string;
    snapshot_id: string;
    currency: string;
    total?: string | null;
    missing?: string[] | null;
    closes?: Record<string, string>;
  } | null;
}

export interface PortfolioMixOutput {
  as_of?: string;
  total: string;
  symphonies: {
    id: string;
    name: string;
    amount: string;
    share: string;
    holdings?: Record<string, string>;
    error?: string;
  }[] | null;
  funds: {
    ticker: string;
    weight: string;
    leverage: string;
  }[] | null;
  exposure: string;
  gross: string;
  indexes: {
    index: string;
    net: string;
    gross: string;
  }[] | null;
  risk?: {
    symphony?: string;
    session: string;
    known_at: string;
    holdings: Record<string, string>;
    vol: number;
    tails: {
      sessions: number;
      var: number;
      cvar: number;
    }[] | null;
    history: number;
  } | null;
  risk_error?: string;
  measuring?: boolean;
}

export interface PortfolioRiskInput {
  /** the portfolio, main when left out */
  portfolio_id?: string;
  /** how many of the latest valued closes to list, 21 when left out */
  sessions?: number;
}

export interface PortfolioRiskOutput {
  as_of?: string;
  total: string;
  cash: string;
  funds: {
    ticker: string;
    weight: string;
    leverage: string;
  }[] | null;
  unmeasured: string[] | null;
  exposure: {
    net: string;
    gross: string;
    indexes: {
      index: string;
      net: string;
      gross: string;
    }[] | null;
  };
  performance: {
    values: {
      session: string;
      value: string;
      flow: string;
      unit_value: string;
    }[] | null;
    return: string;
    drawdown: string;
    max_drawdown: string;
    peak_at?: string;
    skipped_sessions: number;
  };
  risk?: {
    symphony?: string;
    session: string;
    known_at: string;
    holdings: Record<string, string>;
    vol: number;
    tails: {
      sessions: number;
      var: number;
      cvar: number;
    }[] | null;
    history: number;
  } | null;
  risk_error?: string;
  measuring?: boolean;
}

export interface RiskHistoryInput {
  /** symphony name, as the watchlist lists it */
  symphony: string;
  /** sessions to read, newest first, from 1 to 60, default 1 */
  days?: number;
}

export interface RiskHistoryOutput {
  readings: {
    symphony?: string;
    session: string;
    known_at: string;
    holdings: Record<string, string>;
    vol: number;
    tails: {
      sessions: number;
      var: number;
      cvar: number;
    }[] | null;
    history: number;
  }[] | null;
}

export interface RiskMeasureInput {
  /** fraction of the portfolio in each fund by ticker, such as {"TQQQ": "0.6"}; at most 1 in all, the rest is cash */
  holdings: Record<string, string>;
  /** session, default the latest close; a past session is measured with the splits, dividends and bars known now */
  as_of?: string;
}

export interface RiskMeasureOutput {
  symphony?: string;
  session: string;
  known_at: string;
  holdings: Record<string, string>;
  vol: number;
  tails: {
    sessions: number;
    var: number;
    cvar: number;
  }[] | null;
  history: number;
}

export interface SeriesInput {
  /** FRED series id, one of those the tool lists */
  series: string;
  /** first day of the period: the day, the month's first day, or January 1 of a year */
  period: string;
  /** inclusive ALFRED vintage cutoff */
  as_of: string;
}

export interface SeriesOutput {
  status: string;
  value?: {
    series: string;
    period: string;
    valid_from: string;
    valid_through?: string;
    value?: string | null;
  } | null;
}

export interface TrendInput {
  /** exact fund or breadth-universe ticker */
  ticker: string;
}

export interface TrendOutput {
  ticker: string;
  as_of: string;
  price: string;
  average: string;
  distance: number;
  streak: number;
  slope: number;
  rsi: number;
  state: string;
}

export interface WatchlistOutput {
  as_of: string;
  phase: string;
  funds: {
    ticker: string;
    as_of: string;
    price: string;
    average: string;
    distance: number;
    streak: number;
    slope: number;
    rsi: number;
    state: string;
  }[] | null;
  gauges: {
    ticker: string;
    contract?: string;
    price: string;
    prev_close: string;
    change: number;
    as_of: string;
  }[] | null;
  extended: {
    ticker: string;
    after_hours?: {
      date: string;
      prev_close: string;
      price: string;
      change: number;
      volume: string;
      rel_volume: number;
      as_of: string;
    };
    night?: {
      date: string;
      prev_close: string;
      price: string;
      change: number;
      volume: string;
      rel_volume: number;
      as_of: string;
    };
    pre_market?: {
      date: string;
      prev_close: string;
      price: string;
      change: number;
      volume: string;
      rel_volume: number;
      as_of: string;
    };
  }[] | null;
  options: {
    underlying: string;
    spot: string;
    as_of: string;
    call_wall?: string;
    put_wall?: string;
    put_call_oi: number;
    net_gamma: number;
    gamma_strike?: string;
  }[] | null;
  breadth: {
    above: number;
    total: number;
    share: number;
  };
  closures: {
    date: string;
    name: string;
    early_close?: string;
  }[] | null;
  symphonies: {
    id: string;
    name: string;
    as_of?: string;
    holdings?: Record<string, string>;
    held?: Record<string, string>;
    checks: {
      id: string;
      path: string;
      rule: string;
      left: number;
      right: number;
      holds: boolean;
      gap: number;
      weight: string;
      now: Record<string, string>;
      flip: Record<string, string>;
      seen: number;
      run: number;
      rank?: number | null;
      trigger?: {
        ticker: string;
        close: number;
        move: number;
        odds: number;
      } | null;
      spells: number;
      lasted?: number;
      after_5d?: number | null;
    }[] | null;
    near?: {
      id: string;
      rule: string;
      paths: string[] | null;
      checks: string[] | null;
      trigger: {
        ticker: string;
        close: number;
        move: number;
        odds: number;
      };
      weight: string;
      now: Record<string, string>;
      flip: Record<string, string>;
    }[] | null;
    sessions?: number;
    error?: string;
  }[] | null;
}
