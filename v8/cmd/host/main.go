// Command host runs the harness in the marketd container, next to glud, which
// forwards /evals and /runs to it:
//
//   - the suites' evals, replayed on held replies or run live (package host)
//   - the goals' wakes, ticked on the Postgres journal with glud's tools when
//     a live model is set: a market goal for each person glud lists at
//     GET /people, which calls glud as that person, and the nightly memory
//     goal (package goals), kept as the person operator. The notices a
//     market goal keeps go to its person through glud's POST /notify, and its
//     Live Activities through PUT /activities/{name}.
//   - the goals' wake runs of the last days at GET /runs, each goal run's
//     tree and changes at GET /runs/{id...}, and the takes a
//     person's market goal kept at GET /days, /days/latest and /days/{date},
//     and the person's choice on a take's decision at /days/{date}/choice
//   - systems for glud's backtests, at POST /systems/settings and
//     POST /systems/targets
//   - the session records glud writes at POST /sessions/{day}, which wake the
//     market goal after the close
//   - a wake of the caller's market goal now, at POST /wakes
//   - forgetting a person whose glud account is deleted, at DELETE /people/{user}
//   - a run of the caller's market goal kept as a case of their market
//     suite, at POST /cases/{id...}
//   - program views at GET /views/{name}, and the caller's drafts of them and
//     the requests they pin to them at /drafts/ and /requests/ (views.Compose)
//   - the caller's pages and the probes agents run on them as they write, at
//     /pages/ (package pages), when a live model is set
//
// It reads HARNESS_ADDR ("127.0.0.1:8090" when unset: only glud, beside it,
// reaches the host, which trusts the person glud names), DATABASE_URL (a journal
// in memory when unset), MARKET_AGENT_MODEL_BASE_URL (the Worker's model host,
// which holds the credential, and no live model when unset), MARKET_MCP_URL and
// MARKET_MCP_AUTHORIZATION (glud's MCP endpoint and its header), and
// HARNESS_MAX_EVAL_COST (the most one live eval spends, in dollars, 2 when
// unset).
package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/anthropic"
	harnesshttp "github.com/thehydroimpulse/harness-demo/harness/http"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/harness/postgres"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
	"github.com/thehydroimpulse/harness-demo/v8/compose"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/host"
	"github.com/thehydroimpulse/harness-demo/v8/pages"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
	"github.com/thehydroimpulse/harness-demo/v8/views"
	"github.com/thehydroimpulse/harness-demo/v8/views/render"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	journal, err := makeJournal(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	sources, err := suites.Programs()
	if err != nil {
		log.Fatal(err)
	}
	embeddedViews, err := views.Embedded()
	if err != nil {
		log.Fatal(err)
	}
	model := makeModel(os.Getenv("MARKET_AGENT_MODEL_BASE_URL"))
	maxCost, err := makeMaxCost(cmp.Or(os.Getenv("HARNESS_MAX_EVAL_COST"), "2"))
	if err != nil {
		log.Fatal(err)
	}
	hub := &harness.Hub{}
	evals := &host.Evals{Suites: append(suites.Names, suites.MarketName), Live: model, MaxCost: maxCost, Reports: journal}
	operator := harness.Person{ID: "operator", Journal: journal}
	gludMCP := cmp.Or(os.Getenv("MARKET_MCP_URL"), "http://127.0.0.1:8080/mcp")
	gludClient := &http.Client{Transport: host.Authorization{Value: os.Getenv("MARKET_MCP_AUTHORIZATION"), Base: http.DefaultTransport}, Timeout: 2 * time.Minute}
	noticeEmail, err := host.NoticeEmail()
	if err != nil {
		log.Fatal(err)
	}
	tools := &host.Glud{MCP: gludMCP, Client: gludClient}
	defer func() { _ = tools.Close() }()
	ticker := host.Goals{
		Runner:          harness.Runner{Journal: journal, Engine: v8.Engine{Programs: sources}, Model: model, Tools: tools, Stream: host.Log{Stream: hub, Journal: journal}, PersonKinds: goals.PersonKinds},
		Members:         host.Members{Person: operator, People: makeGludURL(gludMCP, "people"), Client: gludClient},
		GludNotices:     host.GludNotices{Person: harness.Person{ID: "glud", Journal: journal}, URL: makeGludURL(gludMCP, "notices"), Client: gludClient},
		Notices:         host.Notices{Person: operator, URL: makeGludURL(gludMCP, ""), Client: gludClient, Email: noticeEmail},
		Interval:        5 * time.Second,
		MembersInterval: 2 * time.Minute,
	}
	mux := http.NewServeMux()
	mux.Handle("/evals", evals.Handler())
	mux.Handle("/evals/", evals.Handler())
	proposals := host.Proposals{Journal: journal}.Handler()
	mux.Handle("/proposals", proposals)
	mux.Handle("/proposals/", proposals)
	mux.Handle("GET /days", host.Days{Journal: journal})
	mux.Handle("GET /days/{date}", host.Days{Journal: journal})
	mux.Handle("GET /days/{date}/choice", host.Choices{Journal: journal})
	mux.Handle("POST /days/{date}/choice", host.Choices{Journal: journal})
	mux.Handle("GET /runs", host.GoalRuns{Journal: journal})
	mux.Handle("GET /runs/{id...}", harnesshttp.Runs{Trees: journal, Hub: hub})
	mux.Handle("GET /records/{id...}", host.Records{Journal: journal})
	library := &views.Library{Journal: journal, Embedded: embeddedViews}
	ownSystems := host.OwnSystems{Journal: journal, Timeout: 10 * time.Second}
	composer := compose.Compose{Journal: journal, PersonHeader: host.PersonHeader, Now: time.Now, Shelves: map[string]compose.Shelf{
		"view":   views.Shelf{Journal: journal, Library: library, Renderer: render.Renderer{Tools: tools}},
		"system": host.SystemShelf{Systems: ownSystems, Tools: tools},
		"agent":  host.AgentShelf{Journal: journal, Model: model, MaxCost: maxCost},
	}, Checks: &compose.Checks{}}.Handler()
	mux.Handle("/requests/", composer)
	mux.Handle("/drafts/", composer)
	mux.Handle("GET /views/{name}", host.Views{Library: library})
	mux.Handle("POST /systems/", host.Systems{Timeout: time.Minute}.Handler())
	mux.Handle("GET /systems", ownSystems.Handler())
	mux.Handle("PUT /systems/{name}", ownSystems.Handler())
	guidance := host.Guidance{Journal: journal}.Handler()
	mux.Handle("GET /guidance", guidance)
	mux.Handle("PUT /guidance/{name}", guidance)
	mux.Handle("POST /sessions/{day}", host.Sessions{Person: harness.Person{ID: "glud", Journal: journal}})
	mux.Handle("POST /wakes", host.Wakes{Journal: journal})
	mux.Handle("DELETE /people/{user}", host.People{Journal: journal})
	mux.Handle("POST /cases/{id...}", host.Cases{Journal: journal})
	if model != nil {
		probes := &pages.Probes{Journal: journal, Runner: ticker.Runner, Grant: 500_000, MaxRunning: 4, Timeout: 5 * time.Minute}
		pageRoutes := pages.Handler{Journal: journal, Probes: probes, Runs: harnesshttp.Runs{Trees: journal, Hub: hub}, PersonHeader: host.PersonHeader, Now: time.Now}.Handler()
		mux.Handle("/pages", pageRoutes)
		mux.Handle("/pages/", pageRoutes)
	}
	server := &http.Server{Addr: cmp.Or(os.Getenv("HARNESS_ADDR"), "127.0.0.1:8090"), Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	g, ctx := errgroup.WithContext(ctx)
	if model != nil {
		g.Go(func() error { return ticker.Run(ctx) })
	}
	g.Go(func() error {
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})
	g.Go(func() error {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	})
	if err := g.Wait(); err != nil {
		log.Fatal(err)
	}
}

func makeJournal(ctx context.Context, url string) (harness.Journal, error) {
	if url == "" {
		return &local.Journal{}, nil
	}
	return postgres.Open(ctx, url)
}

// makeGludURL returns glud's route at path, next to its MCP endpoint.
func makeGludURL(mcpURL, path string) string {
	return strings.TrimSuffix(mcpURL, "/mcp") + "/" + path
}

func makeModel(base string) harness.Model {
	if base == "" {
		return nil
	}
	return anthropic.New(http.DefaultClient, base+"/v1/messages", http.Header{})
}

func makeMaxCost(dollars string) (harness.Micro, error) {
	d, err := strconv.ParseFloat(dollars, 64)
	return harness.Micro(d * 1e6), err
}
