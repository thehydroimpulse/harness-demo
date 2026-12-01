package v8

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/tommie/v8go"
)

// functionHeap is the most a Function's isolate may hold.
const functionHeap = 64 << 20

// Function is TypeScript whose default export turns one JSON value into
// another with no host: no records, no model, no clock. The host uses one to
// draw what a program kept, such as a notice's email, in the same language
// the program wrote it in.
type Function struct {
	name   string
	script string
}

// NewFunction compiles source, which may import the @harness modules.
func NewFunction(name, source string) (Function, error) {
	script, err := Compile(name, source)
	if err != nil {
		return Function{}, err
	}
	return Function{name: name, script: script}, nil
}

// Call runs the function on in, in a fresh isolate that ctx's end stops,
// and decodes what it returns into out. A throw is an error with its message.
func (f Function) Call(ctx context.Context, in, out any) error {
	input, err := json.Marshal(in)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	iso := v8go.NewIsolate(v8go.WithResourceConstraints(16<<20, functionHeap))
	defer iso.Dispose()
	terminated := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(terminated)
		iso.TerminateExecution()
	})
	defer func() {
		if !stop() {
			<-terminated
		}
	}()
	vm := v8go.NewContext(iso)
	defer vm.Close()
	for _, part := range []struct{ name, script string }{
		{"deterministic.js", Deterministic},
		{f.name + ".js", f.script},
		{"call.js", "var __call = (input) => JSON.stringify(main(JSON.parse(input)) ?? null);"},
	} {
		if _, err := vm.RunScript(part.script, part.name); err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
	}
	call, err := vm.Global().Get("__call")
	if err != nil {
		return err
	}
	fn, err := call.AsFunction()
	if err != nil {
		return err
	}
	arg, err := v8go.NewValue(iso, string(input))
	if err != nil {
		return err
	}
	result, err := fn.Call(vm.Global(), arg)
	if jsErr := (*v8go.JSError)(nil); errors.As(err, &jsErr) {
		return errors.New(strings.TrimPrefix(jsErr.Message, "Error: "))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", f.name, err)
	}
	return json.Unmarshal([]byte(result.String()), out)
}
