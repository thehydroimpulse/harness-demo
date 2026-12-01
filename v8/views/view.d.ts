// @harness/view as a view's code sees it, for the composer's prompt. It is kept
// by hand next to ui/src/view/sdk.tsx: change both together.
declare module "@harness/view" {
  import type { ReactNode } from "react";

  export type Json = null | boolean | number | string | Json[] | { [key: string]: Json };

  /** Up, down, waiting on the person (signal), or failed. Most values have none. */
  export type BlockTone = "up" | "down" | "signal" | "failed";
  export type Block =
    | { type: "figures"; figures: { label: string; value: string; change?: string; tone?: BlockTone }[] }
    | { type: "split"; label?: string; parts: { label: string; weight: number; tone?: BlockTone }[] }
    | { type: "rows"; label?: string; rows: { label: string; value?: string; note?: string; tone?: BlockTone }[] }
    | { type: "timeline"; label?: string; items: { at: string; label: string; note?: string; tone?: BlockTone }[] }
    | { type: "compare"; label?: string; columns: string[]; rows: { label: string; values: string[]; tone?: BlockTone }[] }
    | { type: "chart"; label?: string; points: number[]; from?: string; to?: string; tone?: BlockTone }
    | { type: "text"; text: string };

  /** The page, its sections set apart. Every view returns one. */
  export function Page(props: { children?: ReactNode }): ReactNode;
  /** The page's title line: a status Badge, quiet meta text and buttons on the right. */
  export function PageHeader(props: { title: ReactNode; status?: ReactNode; meta?: ReactNode; actions?: ReactNode; as?: "h1" | "h2" }): ReactNode;
  export function Section(props: { title: ReactNode; count?: number; meta?: ReactNode; right?: ReactNode; label?: string; children?: ReactNode }): ReactNode;
  export function Text(props: { tone?: "plain" | "strong" | "quiet" | "failed"; children?: ReactNode }): ReactNode;
  /** A state as a short word in its ink. */
  export function Badge(props: { tone?: "neutral" | "accent" | "done" | "working" | "waiting" | "failed"; count?: number; look?: "word" | "tag" | "chip"; label?: string; children?: ReactNode }): ReactNode;
  /** A number on a lane: an amount (lane) or a position (line). */
  export function Meter(props: { value: number; min?: number; max: number; target?: number; label: string; unit?: string; working?: boolean; failed?: boolean; history?: readonly number[]; size?: "sm" | "md"; variant?: "lane" | "line" }): ReactNode;
  export function Button(props: { variant?: "primary" | "secondary" | "quiet"; size?: "xs" | "sm" | "md"; disabled?: boolean; onClick?: () => void; children?: ReactNode }): ReactNode;
  export function SegmentedControl(props: { label: string; size?: "sm" | "md"; value: string; options: readonly (string | { value: string; label?: string })[]; onChange?: (value: string) => void }): ReactNode;
  /** What is missing, as a short fragment: "No runs yet". */
  export function EmptyState(props: { title: string; body?: ReactNode; action?: ReactNode; plain?: boolean }): ReactNode;
  export function ErrorState(props: { title: string; detail?: string; message?: string; action?: ReactNode; onRetry?: () => void }): ReactNode;
  /** Typed blocks, drawn as notices draw them. */
  export function Blocks(props: { blocks: readonly Block[] }): ReactNode;
  /** The shape of what is loading. */
  export function Skeleton(props: { lines?: number; width?: readonly number[] | "facts" | "rows" | "text"; label?: string }): ReactNode;

  export type Column<R> = {
    key: string;
    label?: string;
    /** A CSS grid track: "56px", "minmax(160px, 240px)", "1fr". */
    width: string;
    align?: "start" | "center" | "end";
    /** Left out when the table is narrow. */
    hide?: boolean;
    cell: (row: R) => ReactNode;
  };
  export function Table<R>(props: {
    label: string;
    columns: readonly Column<R>[];
    rows: readonly R[];
    rowKey: (row: R) => string;
    /** What shows under a row, such as why it failed. */
    expand?: (row: R) => ReactNode | null;
    onOpen?: (row: R) => void;
    empty?: string;
    skeletonRows?: number;
  }): ReactNode;

  /** Reads glud's tool `tool` (its name, such as "jobs") as the viewer, again every `every` milliseconds when given. */
  export function useTool<T = Json>(tool: string, input?: Json, options?: { every?: number }): { data?: T; error?: string; isLoading: boolean; refresh: () => void };
  /** Calls glud's tool `tool` as the viewer when run is called, such as on a press. */
  export function useAction<T = Json>(tool: string): { data?: T; error?: string; isPending: boolean; run: (input?: Json) => Promise<{ data?: T; error?: string }> };
  /** Whether the viewer may call `tool`. Draw no action they may not take. */
  export function useCan(tool: string): boolean;

  export function formatNumber(value: number, options?: Intl.NumberFormatOptions): string;
  export function formatPercent(ratio: number, digits?: number): string;
  export function formatDate(value: Date | string | number, style?: "day" | "date" | "time" | "stamp" | "month"): string;
  export function formatRelative(value: Date | string | number, now?: Date | number): string;
  export function formatAgo(value: Date | string | number, now?: Date | number): string;
  export function formatDuration(ms: number | null | undefined): string;
}
