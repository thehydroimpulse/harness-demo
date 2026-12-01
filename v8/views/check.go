package views

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/compose"
)

// Node is one part of a drawn view, as the view runtime sends the page: a
// part of @harness/view by name, its props, and its children, each a node or
// words.
type Node struct {
	Type     string                     `json:"type"`
	Props    map[string]json.RawMessage `json:"props"`
	Children []json.RawMessage          `json:"children"`
}

// Drawing is a view drawn once its reads are in: its tree, or why it did not
// draw.
type Drawing struct {
	Tree   []json.RawMessage `json:"tree"`
	Failed string            `json:"failed,omitempty"`
}

// Renderer draws a view headless, reading glud's tools as person.
type Renderer interface {
	Render(ctx context.Context, person harness.PersonID, name, source string) (Drawing, error)
}

// Parts are the parts a page draws. The view runtime takes any name, and
// a page draws any other as an error.
var Parts = []string{"Page", "PageHeader", "Section", "Text", "Badge", "Blocks", "Meter", "Button", "SegmentedControl", "EmptyState", "ErrorState", "Skeleton", "Table", "slot"}

// failedTitle is the title the view runtime draws for a part that threw.
const failedTitle = "This view failed to draw"

// NewCheck checks draft against live: it fails a draft that did not draw
// whole, and lists the parts it draws that a page does not have and how its
// outline differs from live's.
func NewCheck(draft, live Drawing) compose.Check {
	check := compose.Check{Failed: draft.Failed, Changes: []compose.Change{}}
	unknown := map[string]bool{}
	var walk func(raw []json.RawMessage)
	walk = func(raw []json.RawMessage) {
		for _, r := range raw {
			var n Node
			if json.Unmarshal(r, &n) != nil || n.Type == "" {
				continue
			}
			if !slices.Contains(Parts, n.Type) {
				unknown[n.Type] = true
			}
			if n.Type == "ErrorState" && check.Failed == "" && string(n.Props["title"]) == fmt.Sprintf("%q", failedTitle) {
				var detail string
				_ = json.Unmarshal(n.Props["detail"], &detail)
				check.Failed = detail
			}
			walk(n.Children)
		}
	}
	walk(draft.Tree)
	check.Unknown = slices.Sorted(func(yield func(string) bool) {
		for t := range unknown {
			if !yield(t) {
				return
			}
		}
	})
	check.Changes = diff(Outline(live.Tree), Outline(draft.Tree))
	return check
}

// maxOutline is the most lines an outline holds.
const maxOutline = 1000

// Outline is a drawn tree as lines, one for each part and each run of words,
// indented by depth: what a person would see change, in text. It holds the
// first maxOutline lines.
func Outline(tree []json.RawMessage) []string {
	var lines []string
	var walk func(raw []json.RawMessage, depth int)
	walk = func(raw []json.RawMessage, depth int) {
		indent := strings.Repeat("  ", depth)
		for _, r := range raw {
			if len(lines) >= maxOutline {
				return
			}
			var words string
			if json.Unmarshal(r, &words) == nil {
				if strings.TrimSpace(words) != "" {
					lines = append(lines, indent+fmt.Sprintf("%q", words))
				}
				continue
			}
			var n Node
			if json.Unmarshal(r, &n) != nil {
				continue
			}
			line := indent + n.Type
			if n.Type == "slot" {
				var name string
				_ = json.Unmarshal(n.Props["name"], &name)
				line = indent + "[" + name + "]"
			} else {
				for _, key := range slices.Sorted(func(yield func(string) bool) {
					for k := range n.Props {
						if !yield(k) {
							return
						}
					}
				}) {
					value := string(n.Props[key])
					if strings.Contains(value, `"$handler"`) {
						value = "fn"
					}
					if len(value) > 80 {
						value = value[:80] + "…"
					}
					line += " " + key + "=" + value
				}
			}
			lines = append(lines, line)
			walk(n.Children, depth+1)
		}
	}
	walk(tree, 0)
	return lines
}

// maxChanges is the most changes a check lists.
const maxChanges = 200

// diff returns the lines b adds to a and removes from it, in order, by
// their longest common subsequence.
func diff(a, b []string) []compose.Change {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	changes := []compose.Change{}
	i, j := 0, 0
	for (i < n || j < m) && len(changes) < maxChanges {
		switch {
		case i < n && j < m && a[i] == b[j]:
			i, j = i+1, j+1
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			changes = append(changes, compose.Change{Line: a[i]})
			i++
		default:
			changes = append(changes, compose.Change{Line: b[j], IsAdded: true})
			j++
		}
	}
	return changes
}
