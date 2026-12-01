package host

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/mcp"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
)

// Members keeps each person glud lists at People (its GET /people, read with
// Client as the operator) a market goal and a memory goal, as Person. A
// person listed in more than one workspace gets none, since glud acts only
// for someone in one. The goals of a person no longer listed, and the single
// goal/market and goal/memory of earlier builds, are retired.
type Members struct {
	Person harness.Person
	People string
	Client *http.Client
}

// Sync reads glud's people once and keeps the goals to match, at now.
func (m Members) Sync(ctx context.Context, now time.Time) error {
	listed, err := m.read(ctx)
	if err != nil {
		return err
	}
	live := map[harness.RecordID]bool{}
	for _, member := range listed {
		for _, g := range member.Goals() {
			live[g.ID] = true
			if err := goals.Keep(ctx, m.Person, now, g); err != nil {
				return err
			}
		}
	}
	kept, err := m.Person.Journal.Records(ctx, harness.Query{Kind: harness.GoalKind})
	if err != nil {
		return err
	}
	for _, r := range kept {
		var g harness.Goal
		if !goals.IsMemberGoal(r.ID) || live[r.ID] || json.Unmarshal(r.Body, &g) != nil {
			continue
		}
		g.ID = r.ID
		if err := goals.Retire(ctx, m.Person, now, g); err != nil {
			return err
		}
	}
	return nil
}

// read returns the people glud lists once each, leaving out anyone listed in
// more than one workspace.
func (m Members) read(ctx context.Context) ([]goals.Member, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.People, nil)
	if err != nil {
		return nil, err
	}
	res, err := m.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", m.People, res.Status)
	}
	var listed []goals.Member
	if err := json.NewDecoder(res.Body).Decode(&listed); err != nil {
		return nil, fmt.Errorf("GET %s: %w", m.People, err)
	}
	count := map[string]int{}
	for _, member := range listed {
		count[member.User]++
	}
	var once []goals.Member
	for _, member := range listed {
		switch {
		case member.User == "":
		case count[member.User] > 1:
			slog.WarnContext(ctx, "no market goal for a person in several workspaces", "user", member.User)
		default:
			once = append(once, member)
		}
	}
	return once, nil
}

// Glud calls glud's MCP tools at MCP. A run of a person's goal calls them as
// that person, its owner, and any other run as the operator. Client carries the
// operator's credentials. Each person's session opens on their first call.
type Glud struct {
	MCP    string
	Client *http.Client

	mu       sync.Mutex
	sessions map[string]mcp.Tools
}

var _ harness.Tools = (*Glud)(nil)

func (g *Glud) Call(ctx context.Context, c harness.ToolCall) (harness.ToolResult, error) {
	tools, err := g.session(ctx, string(c.Owner))
	if err != nil {
		return harness.ToolResult{}, err
	}
	return tools.Call(ctx, c)
}

// Close ends every session.
func (g *Glud) Close() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for user, tools := range g.sessions {
		_ = tools.Close()
		delete(g.sessions, user)
	}
	return nil
}

// session returns the session that acts for user, or for the operator when
// user is empty, and opens it the first time.
func (g *Glud) session(ctx context.Context, user string) (mcp.Tools, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if tools, ok := g.sessions[user]; ok {
		return tools, nil
	}
	client := g.Client
	if user != "" {
		client = &http.Client{Transport: actFor{User: user, Base: g.Client.Transport}, Timeout: g.Client.Timeout}
	}
	tools, err := mcp.Connect(ctx, client, g.MCP)
	if err != nil {
		return mcp.Tools{}, err
	}
	if g.sessions == nil {
		g.sessions = map[string]mcp.Tools{}
	}
	g.sessions[user] = tools
	return tools, nil
}

// actForHeader names the person glud's operator acts for.
const actForHeader = "Glud-User"

// actFor sends User as the person each request acts for, over Base.
type actFor struct {
	User string
	Base http.RoundTripper
}

func (a actFor) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(actForHeader, a.User)
	return cmp.Or[http.RoundTripper](a.Base, http.DefaultTransport).RoundTrip(r)
}
