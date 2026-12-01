package v8_test

import (
	"context"
	"strings"
	"testing"
	"time"

	v8 "github.com/thehydroimpulse/harness-demo/v8"
)

// TestFunction runs TypeScript that imports @harness/notices on a JSON value,
// and turns a throw into an error with its message.
func TestFunction(t *testing.T) {
	f, err := v8.NewFunction("draw", `import { email } from "@harness/notices"; export default email;`)
	if err != nil {
		t.Fatal(err)
	}
	var mail struct{ Subject, HTML, Text string }
	in := map[string]any{"title": "Move KMLM to cash", "body": "It flips at the close",
		"blocks": []any{map[string]any{"type": "figures", "figures": []any{map[string]any{"label": "QQQ", "value": "512.40", "change": "-1.8%", "tone": "down"}}}}}
	if err := f.Call(context.Background(), in, &mail); err != nil {
		t.Fatal(err)
	}
	if mail.Subject != "Move KMLM to cash" || !strings.Contains(mail.HTML, "512.40") || !strings.Contains(mail.Text, "QQQ  512.40  -1.8%") {
		t.Fatalf("mail %+v", mail)
	}
	err = f.Call(context.Background(), map[string]any{"title": "", "body": ""}, &mail)
	if err == nil || err.Error() != "a notice needs a title" {
		t.Fatalf("err %v, want the notice's own message", err)
	}
	loop, err := v8.NewFunction("loop", `export default () => { for (;;) {} };`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := loop.Call(ctx, nil, &mail); err == nil {
		t.Fatal("a function that never returns ran past its context")
	}
}
