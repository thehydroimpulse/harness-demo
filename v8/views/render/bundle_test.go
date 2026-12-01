package render

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
)

var update = flag.Bool("update", false, "write runtime.js again from ui/src/view")

// entry starts the view runtime with no page: the clock, the timers and the
// port are the engine's to drive, as Render does.
const entry = `
import * as React from "react";
import * as jsxRuntime from "react/jsx-runtime";
import * as view from "./sdk";
import { startView } from "./runtime";

let now = 0;
let nextTimer = 1;
const timers = [];
const arm = (f, ms, args, every) => {
  const id = nextTimer++;
  timers.push({ id, at: now + Math.max(0, Number(ms) || 0), run: () => f(...args), every });
  return id;
};
globalThis.setTimeout = (f, ms, ...args) => arm(f, ms, args, 0);
globalThis.setInterval = (f, ms, ...args) => arm(f, ms, args, Math.max(1, Number(ms) || 0));
globalThis.setImmediate = (f, ...args) => arm(f, 0, args, 0);
globalThis.clearTimeout = globalThis.clearInterval = globalThis.clearImmediate = (id) => {
  const at = timers.findIndex((t) => t.id === id);
  if (at >= 0) timers.splice(at, 1);
};
globalThis.queueMicrotask = (f) => void Promise.resolve().then(f);
globalThis.performance = { now: () => now };
const errors = [];
globalThis.console = { log() {}, info() {}, debug() {}, warn() {}, error: (...a) => void errors.push(a.map(String).join(" ")) };

globalThis.__harness = { react: React, "react/jsx-runtime": jsxRuntime, "@harness/view": view };

const outbox = [];
let deliver = null;
const port = { postMessage: (m) => void outbox.push(m), close() {}, set onmessage(f) { deliver = f; }, get onmessage() { return deliver; } };

globalThis.__harnessStart = (module) => {
  try {
    if (typeof module?.default !== "function") throw new Error("The view exports no component");
    startView(module.default, port, view.setBridge);
  } catch (e) {
    outbox.push({ failed: e instanceof Error ? e.message : String(e) });
  }
};
globalThis.__harnessDeliver = (json) => deliver?.({ data: JSON.parse(json) });
// Runs the next timer due by until, and returns whether there was one.
globalThis.__harnessNext = (until) => {
  timers.sort((a, b) => a.at - b.at || a.id - b.id);
  const t = timers[0];
  if (!t || t.at > until) {
    now = Math.max(now, until);
    return false;
  }
  timers.shift();
  now = t.at;
  if (t.every) timers.push({ ...t, at: now + t.every });
  t.run();
  return true;
};
globalThis.__harnessTake = () => JSON.stringify(outbox.splice(0));
`

// TestRuntime checks that runtime.js is the view runtime as ui/src/view
// has it now. go test ./views/render -update writes it again.
func TestRuntime(t *testing.T) {
	ui, err := filepath.Abs("../../../../ui")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ui, "node_modules", "react")); err != nil {
		t.Skip("ui/node_modules is not installed")
	}
	out := api.Build(api.BuildOptions{
		Stdin:             &api.StdinOptions{Contents: entry, ResolveDir: filepath.Join(ui, "src", "view"), Loader: api.LoaderJS, Sourcefile: "headless.js"},
		Bundle:            true,
		Format:            api.FormatIIFE,
		Target:            api.ES2022,
		Platform:          api.PlatformNeutral,
		MainFields:        []string{"main", "module"},
		Define:            map[string]string{"process.env.NODE_ENV": `"production"`},
		MinifyWhitespace:  true,
		MinifySyntax:      true,
		MinifyIdentifiers: true,
		Write:             false,
		LogLevel:          api.LogLevelSilent,
	})
	if len(out.Errors) > 0 {
		t.Fatalf("bundle the runtime: %+v", out.Errors)
	}
	got := "// Code generated from ui/src/view by harness/v8/views/render. DO NOT EDIT.\n" + string(out.OutputFiles[0].Contents)
	if *update {
		if err := os.WriteFile("runtime.js", []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got != Runtime {
		t.Error("runtime.js is not the runtime ui/src/view builds: go test ./views/render -update")
	}
}
