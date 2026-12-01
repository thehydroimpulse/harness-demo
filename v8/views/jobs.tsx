/* Jobs: every one of glud's jobs, with where it stands, how far its latest run got and when it runs next. It reads
 * glud's jobs tool every five seconds, so a run shows moving while the view is open. Opening a failed job shows why.
 * A viewer who may run jobs gets a Run button on each, which calls run_job as them. */
import { useState } from "react";
import { Badge, Button, Meter, Page, PageHeader, Table, Text, formatAgo, formatDate, formatRelative, useAction, useCan, useTool, type Column } from "@harness/view";

type JobState = "never_ran" | "waiting" | "running" | "stalled" | "interrupted" | "succeeded" | "failed";

type Job = {
  name: string;
  state: JobState;
  waiting_for?: string;
  through?: string;
  started?: string;
  finished?: string;
  error?: string;
  failures?: number;
  reached?: string;
  steps?: number;
  total?: number;
  beat?: string;
  next?: string;
};

/** A day glud writes as 2026-11-30, as "Nov 30". A step that is not a day, such as a quarter, shows as glud wrote it. */
const dayOf = (step?: string) => (step && /^\d{4}-\d{2}-\d{2}$/.test(step) ? formatDate(step, "day", { timeZone: "UTC" }) : (step ?? ""));

/** Where the job stands in a word, with the time that matters for it. */
function state(job: Job) {
  switch (job.state) {
    case "waiting":
      return <Badge tone="waiting">Waiting on {job.waiting_for ?? "another job"}</Badge>;
    case "running":
      return <Badge tone="working">Running{job.started ? ` since ${formatAgo(job.started)}` : ""}</Badge>;
    case "stalled":
      return <Badge tone="failed">Stalled{job.beat ? ` since ${formatAgo(job.beat)}` : ""}</Badge>;
    case "interrupted":
      return <Badge tone="failed">Interrupted{job.started ? ` ${formatAgo(job.started)}` : ""}</Badge>;
    case "failed":
      return <Badge tone="failed">Failed{(job.failures ?? 0) > 1 ? ` ×${job.failures}` : ""}{job.finished ? ` ${formatAgo(job.finished)}` : ""}</Badge>;
    case "succeeded":
      return <Text>{job.finished ? formatAgo(job.finished) : ""}</Text>;
    default:
      return <Text tone="quiet">Never</Text>;
  }
}

/** How far the latest run got: steps against what it expects when it can tell, else the count. */
function progress(job: Job) {
  const steps = job.steps ?? 0;
  if (job.total) {
    return <Meter size="sm" label="Steps" value={steps} max={job.total} unit={`/ ${job.total.toLocaleString()}`} working={job.state === "running"} failed={job.state === "stalled" || job.state === "failed"} />;
  }
  return <Text tone="quiet">{steps ? steps.toLocaleString() : ""}</Text>;
}

const live = new Set<JobState>(["waiting", "running", "stalled"]);

const columns: Column<Job>[] = [
  { key: "name", label: "Job", width: "minmax(160px, 1fr)", cell: (j) => <Text tone="strong">{j.name}</Text> },
  { key: "state", label: "Now", width: "minmax(140px, 220px)", cell: state },
  { key: "progress", label: "Steps", width: "minmax(120px, 180px)", hide: true, cell: progress },
  { key: "reached", label: "Reached", width: "minmax(100px, 160px)", hide: true, cell: (j) => <Text tone="quiet">{dayOf(j.reached ?? j.through)}</Text> },
  { key: "next", label: "Next run", width: "minmax(100px, 160px)", hide: true, cell: (j) => <Text tone="quiet">{j.next ? formatRelative(j.next) : "On demand"}</Text> },
];

export default function Jobs() {
  const read = useTool<{ jobs: Job[] }>("jobs", {}, { every: 5_000 });
  const canRun = useCan("run_job");
  const run = useAction("run_job");
  const [opened, setOpened] = useState<string | null>(null);
  /* Why a start from this view was refused, by job. How a run went is in the list. */
  const [refused, setRefused] = useState<Record<string, string>>({});
  const [starting, setStarting] = useState<string | null>(null);
  const start = async (name: string) => {
    setStarting(name);
    const call = await run.run({ name, key: `${name}-${Date.now()}` });
    setStarting(null);
    setRefused(({ [name]: _, ...rest }) => (call.error ? { ...rest, [name]: call.error } : rest));
    read.refresh();
  };
  const jobs = read.data?.jobs;
  const withRun: Column<Job>[] = canRun
    ? [...columns, { key: "run", width: "72px", align: "end", cell: (j) => <Button variant="secondary" size="sm" disabled={live.has(j.state) || starting === j.name} onClick={() => void start(j.name)}>Run</Button> }]
    : columns;
  const detail = (j: Job) => {
    const why = refused[j.name] ?? (j.state === "failed" || opened === j.name ? j.error : undefined);
    return why ? <Text tone="failed">{why}</Text> : null;
  };
  return (
    <Page>
      <PageHeader title="Jobs" meta={jobs ? `${jobs.length}` : undefined} />
      {read.error && !jobs ? (
        <Text tone="failed">{read.error}</Text>
      ) : (
        <Table
          label="Jobs"
          columns={withRun}
          rows={jobs ?? []}
          rowKey={(j) => j.name}
          skeletonRows={jobs ? undefined : 8}
          onOpen={(j) => setOpened((o) => (o === j.name ? null : j.name))}
          expand={detail}
          empty="No jobs"
        />
      )}
    </Page>
  );
}
