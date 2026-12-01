// Command recallrace races recall programs on notes that take two steps to
// read: one note states who a supplier is, another what we pay it on, and each
// question names the supplier by who it is, never by its id. It needs no
// model, so a race costs nothing.
//
//	go run ./cmd/recallrace -cases 50 -noise 200 hops.ts
//
// Each argument is a TypeScript recall program to race beside the built-in
// ones, kept as a program record named after its file, as a scope would
// write it. For each program it prints how often the note that holds the answer comes
// first, in the top five, or not at all.
//
// The questions ask about suppliers. With -model, a model first writes a
// recall program on questions about clients, worded otherwise: it sees the
// default program and, after each program it writes, its score and three
// questions it missed. The best one it writes then races on the suppliers,
// which it never saw, and goes to -out.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/anthropic"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/harness/openai"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
)

// world is how one set of questions writes its notes: who each one is, by
// where and what, and a fact about it that names it only by id.
type world struct {
	places, trades, facts []string
	// id, who and fact are formats of a number, an id, and an id.
	id, who, fact string
	// whoText takes the id, trade and place. factText takes the id and fact,
	// and question takes the trade and place.
	whoText, factText, question string
}

// The model writes programs on clients, and they race on suppliers, whose
// notes and questions are worded otherwise, so a program that only parses
// the clients' wording does not carry over.
var (
	clients = world{
		places:   []string{"Oslo", "Lyon", "Osaka", "Bergen", "Porto", "Zurich", "Leeds", "Malmo"},
		trades:   []string{"shipping", "dental", "solar", "timber", "brewing", "freight", "textile", "salmon"},
		facts:    []string{"NOK", "EUR", "JPY", "CHF", "GBP", "SEK", "DKK", "USD"},
		id:       "client-%d",
		who:      "about/%s",
		fact:     "fx/%s",
		whoText:  "%s is the %s firm in %s.",
		factText: "%s reports totals in %s.",
		question: "What currency does the %s firm in %s report totals in?",
	}
	suppliers = world{
		places:   []string{"Turin", "Gdansk", "Busan", "Leipzig", "Tampere", "Graz", "Ghent", "Brno"},
		trades:   []string{"copper wire", "glass vials", "pallets", "fasteners", "resin", "cardboard", "bearings", "labels"},
		facts:    []string{"net 15", "net 30", "net 45", "net 60", "cash on delivery", "half up front", "2/10 net 30", "letter of credit"},
		id:       "vendor%03d",
		who:      "profile/%s",
		fact:     "billing/%s",
		whoText:  "Our %[2]s comes from %[1]s, out of %[3]s.",
		factText: "Pay %s on %s.",
		question: "On what terms do we pay the %s maker in %s?",
	}
)

func main() {
	cases := flag.Int("cases", 50, "questions to ask")
	noise := flag.Int("noise", 200, "other clients kept beside each question's")
	model := flag.String("model", "", "a model to write a recall program, such as openai/gpt-6.2-sol")
	rounds := flag.Int("rounds", 4, "programs the model may write")
	out := flag.String("out", "written.ts", "where the best written program goes")
	flag.Parse()
	sources, err := programs.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	race := race{sources: sources, noise: *noise}
	var entrants []entrant
	for _, path := range flag.Args() {
		source, err := os.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		entrants = append(entrants, entrant{name: strings.TrimSuffix(filepath.Base(path), ".ts"), source: string(source)})
	}
	if *model != "" {
		written, err := write(ctx, gateway(*model), *model, race, clients, questions(0, *cases), *rounds)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(*out, []byte(written.source), 0o644); err != nil {
			log.Fatal(err)
		}
		entrants = append(entrants, written)
	}
	// The model never sees a supplier.
	results, err := race.run(ctx, suppliers, entrants, questions(1000, *cases))
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range results {
		fmt.Println(r.summary())
	}
}

func questions(from, n int) []int {
	ids := make([]int, n)
	for i := range ids {
		ids[i] = from + i
	}
	return ids
}

func gateway(model string) harness.Model {
	account, token := os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("CLOUDFLARE_API_TOKEN")
	if strings.HasPrefix(model, "openai/") {
		return openai.Gateway(http.DefaultClient, account, "harness", token)
	}
	return anthropic.Gateway(http.DefaultClient, account, "harness", token)
}

// entrant is a recall program to race that is not built in.
type entrant struct {
	name, source string
}

// race puts each question to a journal of its own, with noise other clients.
type race struct {
	sources map[harness.Program]string
	noise   int
}

// result is how one recall program did on the questions.
type result struct {
	name   string
	ranks  []int
	misses []miss
	// failed is why the program failed, when it did. It then ranks nothing.
	failed string
}

// miss is a question a program did not answer first.
type miss struct {
	question string
	found    []harness.Record
	want     harness.Write
}

func (r result) summary() string {
	if r.failed != "" {
		return fmt.Sprintf("%s: failed: %s", r.name, r.failed)
	}
	var first, top, missing int
	for _, at := range r.ranks {
		switch {
		case at == 0:
			missing++
		case at == 1:
			first++
			top++
		case at <= 5:
			top++
		}
	}
	return fmt.Sprintf("%s: first in %d of %d, in the top five in %d, missing in %d", r.name, first, len(r.ranks), top, missing)
}

// first is how many questions r answered first.
func (r result) first() int {
	n := 0
	for _, at := range r.ranks {
		if at == 1 {
			n++
		}
	}
	return n
}

// run races the built-in recall programs and entrants on questions of w.
func (race race) run(ctx context.Context, w world, entrants []entrant, questions []int) ([]result, error) {
	racers := []harness.Program{programs.Recall, programs.RecallRecent}
	var written []harness.Write
	for _, e := range entrants {
		p := harness.Program{Name: e.name, Version: "v1"}
		body, err := json.Marshal(map[string]string{"source": e.source})
		if err != nil {
			return nil, err
		}
		written = append(written, harness.Write{ID: v8.ProgramID(p), Kind: "program", Body: body})
		racers = append(racers, p)
	}
	results := make([]result, len(racers))
	for i, p := range racers {
		results[i].name = p.Name
	}
	for _, q := range questions {
		j := &local.Journal{}
		notes, question, want := w.ask(q, race.noise)
		if err := keep(ctx, j, append(slices.Clone(written), notes...)); err != nil {
			return nil, err
		}
		r := harness.Runner{Journal: j, Engine: v8.Engine{Programs: race.sources}}
		for i, p := range racers {
			if results[i].failed != "" {
				continue
			}
			found, err := recall(ctx, r, harness.ScopeID(fmt.Sprintf("%s/%d", p.Name, q)), p, question)
			if err != nil {
				results[i].failed = err.Error()
				continue
			}
			at := rank(found, want.ID)
			results[i].ranks = append(results[i].ranks, at)
			if at != 1 {
				results[i].misses = append(results[i].misses, miss{question: question, found: found, want: want})
			}
		}
	}
	return results, nil
}

// ask is question i of w: the notes kept, the question, and the note that
// holds the answer. Others share the place or the trade of the one asked about,
// but never both.
func (w world) ask(i, noise int) ([]harness.Write, string, harness.Write) {
	rng := rand.New(rand.NewPCG(uint64(i), 17))
	place, trade := rng.IntN(len(w.places)), rng.IntN(len(w.trades))
	var notes []harness.Write
	add := func(n, p, t int) harness.Write {
		id := fmt.Sprintf(w.id, 100+n)
		who := note(fmt.Sprintf(w.who, id), fmt.Sprintf(w.whoText, id, w.trades[t], w.places[p]))
		fact := note(fmt.Sprintf(w.fact, id), fmt.Sprintf(w.factText, id, w.facts[rng.IntN(len(w.facts))]))
		notes = append(notes, who, fact)
		return fact
	}
	want := add(0, place, trade)
	for n := 1; n <= noise; n++ {
		p, t := rng.IntN(len(w.places)), rng.IntN(len(w.trades))
		if p == place && t == trade {
			t = (t + 1) % len(w.trades)
		}
		add(n, p, t)
	}
	rng.Shuffle(len(notes), func(a, b int) { notes[a], notes[b] = notes[b], notes[a] })
	return notes, fmt.Sprintf(w.question, w.trades[trade], w.places[place]), want
}

func note(id, text string) harness.Write {
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		panic(err)
	}
	return harness.Write{ID: harness.RecordID(id), Kind: "note", Body: body}
}

// keep commits writes as a scope of their own.
func keep(ctx context.Context, j *local.Journal, writes []harness.Write) error {
	keeper := local.Engine{programs.RLM: func(ctx context.Context, run *harness.Run, _ json.RawMessage) (json.RawMessage, error) {
		if _, err := run.Commit(ctx, harness.Transition{Writes: writes}); err != nil {
			return nil, err
		}
		return json.RawMessage(`null`), nil
	}}
	if err := j.Open(ctx, harness.Scope{ID: "keep", Program: programs.RLM, Input: json.RawMessage(`null`)}); err != nil {
		return err
	}
	return harness.Runner{Journal: j, Engine: keeper}.Run(ctx, "keep", time.Now())
}

// recall runs recall program p on question as scope id and returns the notes
// it found.
func recall(ctx context.Context, r harness.Runner, id harness.ScopeID, p harness.Program, question string) ([]harness.Record, error) {
	input, err := json.Marshal(map[string]string{"question": question})
	if err != nil {
		return nil, err
	}
	if err := r.Journal.Open(ctx, harness.Scope{ID: id, Program: p, Input: input}); err != nil {
		return nil, err
	}
	if err := r.Run(ctx, id, time.Now()); err != nil {
		return nil, err
	}
	s, err := r.Journal.Scope(ctx, id)
	if err != nil {
		return nil, err
	}
	done, ok := s.State.(harness.Done)
	if !ok {
		return nil, fmt.Errorf("%s ended %+v", id, s.State)
	}
	var found []harness.Record
	return found, json.Unmarshal(done.Result, &found)
}

// rank is where want comes in found, from 1, or 0 when it isn't there.
func rank(found []harness.Record, want harness.RecordID) int {
	for i, r := range found {
		if r.ID == want {
			return i + 1
		}
	}
	return 0
}
