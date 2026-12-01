// Package views compiles program views, the React components a program
// exports to draw its records and reads. A view runs in the browser, in a
// worker with no network, and imports react and @harness/view from the page's
// runtime rather than bundling its own copies.
package views

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

//go:embed *.tsx
var files embed.FS

// Declarations is @harness/view as TypeScript declarations, for a prompt.
//
//go:embed view.d.ts
var Declarations string

// Example is the TSX of the jobs view, a view to write others like.
//
//go:embed jobs.tsx
var Example string

// shared are the modules a view imports from the page's runtime, which keeps
// them on globalThis.__harness by name.
var shared = map[string]bool{"react": true, "react/jsx-runtime": true, "@harness/view": true}

// sharedPlugin resolves the shared modules to the runtime's copies.
var sharedPlugin = api.Plugin{
	Name: "harness-view-shared",
	Setup: func(b api.PluginBuild) {
		b.OnResolve(api.OnResolveOptions{Filter: `^(react|react/jsx-runtime|@harness/view)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
			return api.OnResolveResult{Path: args.Path, Namespace: "shared"}, nil
		})
		b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "shared"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
			if !shared[args.Path] {
				return api.OnLoadResult{}, fmt.Errorf("%s is not shared with views", args.Path)
			}
			contents := fmt.Sprintf("module.exports = globalThis.__harness[%q];", args.Path)
			return api.OnLoadResult{Contents: &contents, Loader: api.LoaderJS}, nil
		})
	},
}

// Compile compiles a view's TSX to one ES module whose default export is the
// view's component.
func Compile(name, source string) (string, error) {
	return compile(name, source, api.FormatESModule, "")
}

// CompileScript compiles a view's TSX to one script that keeps its module in
// global, whose default is the view's component, for an engine that runs
// scripts and not modules.
func CompileScript(name, source, global string) (string, error) {
	return compile(name, source, api.FormatIIFE, global)
}

func compile(name, source string, format api.Format, global string) (string, error) {
	out := api.Build(api.BuildOptions{
		Stdin:       &api.StdinOptions{Contents: source, Loader: api.LoaderTSX, Sourcefile: name + ".tsx"},
		Bundle:      true,
		Format:      format,
		GlobalName:  global,
		Target:      api.ES2022,
		JSX:         api.JSXAutomatic,
		Write:       false,
		Plugins:     []api.Plugin{sharedPlugin},
		LogLevel:    api.LogLevelSilent,
		TreeShaking: api.TreeShakingTrue,
	})
	if len(out.Errors) > 0 {
		var errs []string
		for _, e := range out.Errors {
			errs = append(errs, e.Text)
		}
		return "", fmt.Errorf("%s.tsx: %s", name, strings.Join(errs, "; "))
	}
	return string(out.OutputFiles[0].Contents), nil
}

// Embedded returns the TSX of every view kept in this package, by name,
// once each compiles.
func Embedded() (map[string]string, error) {
	names, err := fs.Glob(files, "*.tsx")
	if err != nil {
		return nil, err
	}
	sources := make(map[string]string, len(names))
	for _, file := range names {
		source, err := files.ReadFile(file)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(file, ".tsx")
		if _, err := Compile(name, string(source)); err != nil {
			return nil, err
		}
		sources[name] = string(source)
	}
	return sources, nil
}
