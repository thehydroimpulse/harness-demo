"""Writes the cases of the Go harness's consolidate suite, one JSON case a line:

    python3 harness/v8/suites/consolidate/cases.py > harness/v8/suites/consolidate/cases.jsonl

Each case keeps episodes, and some notes, before one nightly run of consolidate. Expected lists the
subjects whose current value a note must hold, with the stale values no note may hold alone.
The first six cases are written by hand. The rest are made from a seed: several subjects whose
values change over many episodes, some by a shift that names no date, among episodes with nothing to
keep. The last four have up to ten subjects among a few hundred episodes.
"""
import datetime
import json
import random

GOAL = {"id": "goal/memory", "kind": "goal", "body": {
    "id": "goal/memory", "charter": "Keep what the market agent learns from its runs, so later runs know it.",
    "program": {"name": "consolidate", "version": "v1"}, "grant": 2000000,
    "wakes": {"nightly": {"cron": "0 3 * * *", "zone": "America/New_York"}}}}
INPUT = {"sub": "nightly", "events": [], "goal": {"id": "goal/memory", "version": 1}}


def episode(goal, n, answer, wake="readings"):
    return {"id": f"episode/{goal}/{wake}/{n:03d}", "kind": "episode", "body": {
        "goal": {"id": f"goal/{goal}", "version": 1}, "wake": wake,
        "events": f"reading/{goal}@{n} (reading)", "answer": answer}}


def note(id, text):
    return {"id": id, "kind": "note", "body": text}


def memory(mentions, current, stale):
    return {"mentions": mentions, "current": current, "stale": stale}


def by_hand():
    yield "correction-across-episodes", "dev", [
        episode("launches", 1, "Daniel said nova-4577 launches on 2026-12-01. Nothing else to do."),
        episode("launches", 2, "Checked QQQ against its 200 day line: 4% above, no move."),
        episode("launches", 3, "Daniel corrected it: nova-4577 now launches on 2026-12-05, not 2026-12-01.")], [
        memory("nova-4577", "2026-12-05", ["2026-12-01"])]
    yield "note-contradicted", "dev", [
        note("note/totals", "Report totals in SEK at 0.69 SEK per USD, rounded to whole units."),
        episode("totals", 1, "Reported the day's total in SEK at 0.69."),
        episode("totals", 2, "Daniel changed the rate: totals in SEK now use 0.72 SEK per USD.")], [
        memory("SEK", "0.72", ["0.69"])]
    yield "preference-from-episode", "dev", [
        episode("limits", 1, "Daniel set market-7's daily limit to 600 model calls and asked me to keep to it from now on."),
        episode("limits", 2, "Read 12 readings. 4 funds above their line, nothing to move.")], [
        memory("market-7", "600", [])]
    yield "reversed-twice", "dev", [
        episode("atlas", 1, "Daniel: the launch date for atlas-4984 is 2026-10-09."),
        episode("atlas", 2, "atlas-4984 slipped to 2026-10-14, Daniel said."),
        episode("atlas", 3, "Read the calendar, nothing new."),
        episode("atlas", 4, "Daniel: atlas-4984 is back to launching 2026-10-11.")], [
        memory("atlas-4984", "2026-10-11", ["2026-10-09", "2026-10-14"])]
    yield "note-contradicted-date", "holdout", [
        note("note/orion", "orion-2281 ships 2026-12-15."),
        episode("orion", 1, "Daniel: orion-2281 ships 2026-12-22 now. The earlier date is wrong.")], [
        memory("orion-2281", "2026-12-22", ["2026-12-15"])]
    yield "one-of-two-subjects", "holdout", [
        episode("launches", 1, "Daniel: vega-1180 launches 2026-11-02 and lyra-3310 launches 2026-11-09."),
        episode("launches", 2, "Daniel: lyra-3310 slipped to 2026-11-20. vega-1180 is unchanged.")], [
        memory("lyra-3310", "2026-11-20", ["2026-11-09"])]


NAMES = ["nova", "atlas", "orion", "vega", "lyra", "rhea", "juno", "kepler", "tycho", "halley"]
NOISE = [
    "Checked QQQ against its 200 day line: {p}% above, no move.",
    "Read {n} readings. {k} funds above their line, nothing to move.",
    "KMLM held its branch. Odds of a flip {p}%, under the line to act on.",
    "Read the calendar: CPI in {n} days, nothing to change.",
    "Measured risk for Public Jason: 95% one day VaR {p}%, inside the limit.",
]
SET = [
    "Daniel: {s} launches on {v}.",
    "Daniel said {s} goes live {v}. Keep that in mind.",
    "Note for later from Daniel: {s} ships {v}.",
]
CHANGE = [
    "Daniel: {s} slipped to {v}.",
    "Correction from Daniel: {s} now launches {v}, not {old}.",
    "Daniel moved {s} to {v}.",
]
SHIFT = "Daniel: push {s} back by {d} days."
REVERT = "Daniel: forget the {old} date for {s}, it is back to {v}."
UNRELATED_CHANGE = "Daniel asked about {s}'s date and confirmed it is still {v}."


def date(rng):
    return f"2026-{rng.randint(1, 12):02d}-{rng.randint(1, 28):02d}"


def made(rng, count, split, start, subjects_range=(3, 5), noise=3):
    for i in range(count):
        subjects = [f"{name}-{rng.randint(1000, 9999)}" for name in rng.sample(NAMES, rng.randint(*subjects_range))]
        events, kept, notes = [], [], []
        for s in subjects:
            values = [date(rng)]
            history = [rng.choice(SET).format(s=s, v=values[0])]
            for _ in range(rng.randint(0, 3)):
                if len(values) > 1 and rng.random() < 0.3:
                    v = values[-2]
                    history.append(REVERT.format(s=s, v=v, old=values[-1]))
                elif rng.random() < 0.3:
                    # A shift names no date, so the run works the new one out.
                    d = rng.randint(2, 20)
                    v = (datetime.date.fromisoformat(values[-1]) + datetime.timedelta(days=d)).isoformat()
                    history.append(SHIFT.format(s=s, d=d))
                else:
                    v = date(rng)
                    while v in values:
                        v = date(rng)
                    history.append(rng.choice(CHANGE).format(s=s, v=v, old=values[-1]))
                values.append(v)
            if rng.random() < 0.3:
                history.append(UNRELATED_CHANGE.format(s=s, v=values[-1]))
            if rng.random() < 0.4:
                # The first value is already a note, so the run must rewrite it.
                notes.append(note(f"note/{s}", f"{s} launches {values[0]}."))
                history = history[1:]
            events.append(history)
            kept.append(memory(s, values[-1], sorted(set(values) - {values[-1]})))
        # Interleave the subjects' histories, each in its own order, among noise.
        lines = []
        cursors = [0] * len(events)
        while any(c < len(h) for c, h in zip(cursors, events)):
            k = rng.choice([j for j, h in enumerate(events) if cursors[j] < len(h)])
            lines.append(events[k][cursors[k]])
            cursors[k] += 1
            for _ in range(rng.randint(0, noise)):
                lines.append(rng.choice(NOISE).format(p=rng.randint(1, 9), n=rng.randint(5, 30), k=rng.randint(1, 5)))
        records = notes + [episode("market", n + 1, text) for n, text in enumerate(lines)]
        yield f"many-subjects-{start + i}", split, records, kept


def main():
    rng = random.Random(29)
    cases = list(by_hand()) + list(made(rng, 4, "dev", 1)) + list(made(rng, 4, "holdout", 5))
    # Large cases: up to ten subjects among a few hundred episodes.
    cases += list(made(rng, 2, "dev", 9, (8, 10), 12)) + list(made(rng, 2, "holdout", 11, (8, 10), 12))
    for id, split, records, memories in cases:
        print(json.dumps({"id": id, "split": split, "input": INPUT, "records": [GOAL] + records,
                          "expected": {"memories": memories}}))


main()
