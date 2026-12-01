# V8 harness reference

A reference for running TypeScript programs in V8 from Go (through `github.com/tommie/v8go`) in a codemode loop. It is copied from another project with its names made generic.

This folder is for reading, not building.

- `go.mod` keeps `replace` lines for the `harness` module at `../` and a `glud` module at `../../glud`. Neither exists in this repository, so the module does not compile here.
- Because `v8` has its own `go.mod`, a Go module at the repository root skips it in `go build ./...` and `go test ./...`.
- Where its dependencies exist, it builds with `CC=clang-21 CXX=clang++-21 CGO_CXXFLAGS=-nostdinc++`.

Where to start:

- `engine.go`: runs each program in its own V8 isolate. esbuild compiles the TypeScript, and the host ops are bound into the isolate.
- `function.go`: runs a single JavaScript function in a small isolate with a heap limit.
- `prelude.js`, `deterministic.js`, `sdk.ts`, `engine.ts`: what a program sees inside V8.
- `programs/`: TypeScript programs, such as the RLM loop in `rlm.ts`.
- `host/`: the application host around the engine (goals, runs, wakes, notices).
