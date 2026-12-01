package v8

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Position is a place in a program's source: a line and a column, both
// from 1. The zero Position is no place.
type Position struct {
	Line   int `json:"line,omitempty"`
	Column int `json:"column,omitempty"`
}

// sourceMap is where each piece of a compiled script came from in one
// source file: per script line, the columns that start a piece, in order.
type sourceMap [][]mapping

// mapping is one piece of a script line: the column it starts at, from 0,
// and its line and column in the source, from 0.
type mapping struct {
	column, sourceLine, sourceColumn int
}

// parseSourceMap reads a version 3 source map, keeping the pieces that come
// from file. It is empty for a map it can't read.
func parseSourceMap(raw []byte, file string) sourceMap {
	var m struct {
		Sources  []string `json:"sources"`
		Mappings string   `json:"mappings"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	want := slices.IndexFunc(m.Sources, func(s string) bool { return s == file || strings.HasSuffix(s, "/"+file) })
	if want < 0 {
		return nil
	}
	var out sourceMap
	// The fields are deltas: the column from the line's last piece, and the
	// source, line and column from the map's last piece.
	var source, line, column int
	for _, text := range strings.Split(m.Mappings, ";") {
		var pieces []mapping
		generated := 0
		for _, segment := range strings.Split(text, ",") {
			fields := decodeVLQ(segment)
			if len(fields) < 4 {
				if len(fields) > 0 {
					generated += fields[0]
				}
				continue
			}
			generated += fields[0]
			source += fields[1]
			line += fields[2]
			column += fields[3]
			if source == want {
				pieces = append(pieces, mapping{generated, line, column})
			}
		}
		out = append(out, pieces)
	}
	return out
}

// decodeVLQ reads a segment's base64 VLQ numbers.
func decodeVLQ(segment string) []int {
	const digits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var out []int
	value, shift := 0, 0
	for _, c := range segment {
		d := strings.IndexRune(digits, c)
		if d < 0 {
			return nil
		}
		value += (d & 31) << shift
		if d&32 != 0 {
			shift += 5
			continue
		}
		if value&1 != 0 {
			out = append(out, -(value >> 1))
		} else {
			out = append(out, value>>1)
		}
		value, shift = 0, 0
	}
	return out
}

// SourcePosition is the place in the program's TypeScript that the
// script's line and column, both from 1, came from. It is false for a
// place in another module, such as @harness/engine, or outside the script.
func (s Script) SourcePosition(line, column int) (Position, bool) {
	if line < 1 || line > len(s.sourceMap) {
		return Position{}, false
	}
	pieces := s.sourceMap[line-1]
	i, found := slices.BinarySearchFunc(pieces, column-1, func(m mapping, c int) int { return m.column - c })
	if !found {
		i--
	}
	if i < 0 {
		return Position{}, false
	}
	m := pieces[i]
	return Position{Line: m.sourceLine + 1, Column: m.sourceColumn + 1}, true
}

// stackPlace is a place in a stack trace, "name.js:12:5".
var stackPlace = regexp.MustCompile(`([\w.@/-]+\.js):(\d+):(\d+)`)

// ThrownAt is the first place in a stack trace that is in the program's own
// TypeScript, for a script run under the name file.
func (s Script) ThrownAt(stack, file string) (Position, bool) {
	for _, m := range stackPlace.FindAllStringSubmatch(stack, -1) {
		if m[1] != file {
			continue
		}
		line, _ := strconv.Atoi(m[2])
		column, _ := strconv.Atoi(m[3])
		if p, ok := s.SourcePosition(line, column); ok {
			return p, true
		}
	}
	return Position{}, false
}
