// SPDX-License-Identifier: AGPL-3.0-only

package version

// Unified diffs, in Go: what a version history records and replays.
//
// ⭐ Version history used to run the system `diff -u` and `patch`, which a
// stock Windows does not have, so every edit there lost its version. These
// write and apply the same format, with no program outside this binary.
//
// ⛔ THE FORMAT IS SHARED. The bash CLI writes its diffs with `diff -u` and
// replays them with `patch`, over the same .versions files, so what is
// written here must be a diff `patch` applies, and what is read here must be
// any diff `diff -u` wrote (both are tested against the real tools). The
// hunks need not be the ones GNU diff would choose: any correct unified diff
// applies, and every rebuilt version is checked against its hash before it is
// returned.

import (
	"fmt"
	"strconv"
	"strings"
)

// diffContext is the number of unchanged lines around each change, as
// `diff -u` writes them.
const diffContext = 3

// maxEditDistance bounds the search for the smallest edit. Past it the
// changed middle is recorded as one replacement: still a correct diff, only a
// larger one, and memory stays bounded on a rewrite of a long text.
const maxEditDistance = 4000

// splitLines splits s into lines that keep their "\n"; the last has none
// when s does not end in one.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// editOp is one step of an edit script: '=' keeps a line, '-' drops an old
// one, '+' adds a new one.
type editOp byte

// editScript is the steps turning a into b.
func editScript(a, b []string) []editOp {
	// Common prefix and suffix first: most edits touch a few lines of a long
	// text, and this keeps the search to the part that changed.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ops := make([]editOp, 0, len(a)+len(b))
	for i := 0; i < pre; i++ {
		ops = append(ops, '=')
	}
	ops = append(ops, myers(a[pre:len(a)-suf], b[pre:len(b)-suf])...)
	for i := 0; i < suf; i++ {
		ops = append(ops, '=')
	}
	return ops
}

// myers is the shortest edit script from a to b (Myers, 1986), or one
// replacement of all of a by all of b when the edit is longer than
// maxEditDistance.
func myers(a, b []string) []editOp {
	n, m := len(a), len(b)
	replaceAll := func() []editOp {
		ops := make([]editOp, 0, n+m)
		for i := 0; i < n; i++ {
			ops = append(ops, '-')
		}
		for i := 0; i < m; i++ {
			ops = append(ops, '+')
		}
		return ops
	}
	if n == 0 || m == 0 {
		return replaceAll()
	}
	limit := n + m
	if limit > maxEditDistance {
		limit = maxEditDistance
	}
	off := limit + 1
	v := make([]int, 2*limit+3)
	// trace[d] is v's window [-d-1, d+1] as it stood before step d.
	var trace [][]int
	at := func(w []int, d, k int) int { return w[k+d+1] }
	found := -1
	for d := 0; d <= limit && found < 0; d++ {
		trace = append(trace, append([]int(nil), v[off-d-1:off+d+2]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = d
				break
			}
		}
	}
	if found < 0 {
		return replaceAll()
	}
	// Walk back from the end, then reverse.
	rev := make([]editOp, 0, n+m)
	x, y := n, m
	for d := found; d >= 0; d-- {
		w := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && at(w, d, k-1) < at(w, d, k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := at(w, d, prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			rev = append(rev, '=')
			x--
			y--
		}
		if d > 0 {
			if x == prevX {
				rev = append(rev, '+')
			} else {
				rev = append(rev, '-')
			}
			x, y = prevX, prevY
		}
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// unifiedDiff is the unified diff turning oldText into newText, in the form
// `diff -u` writes ("" when they are the same). The file names are
// placeholders: `patch` is always handed the file to change.
func unifiedDiff(oldText, newText string) string {
	if oldText == newText {
		return ""
	}
	a, b := splitLines(oldText), splitLines(newText)
	ops := editScript(a, b)

	// Each op's position in a and in b.
	type pos struct{ i, j int }
	at := make([]pos, len(ops)+1)
	for n, i, j := 0, 0, 0; n <= len(ops); n++ {
		at[n] = pos{i, j}
		if n == len(ops) {
			break
		}
		switch ops[n] {
		case '=':
			i++
			j++
		case '-':
			i++
		case '+':
			j++
		}
	}

	var sb strings.Builder
	sb.WriteString("--- old\n+++ new\n")
	writeLine := func(prefix byte, line string) {
		sb.WriteByte(prefix)
		sb.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			sb.WriteString("\n\\ No newline at end of file\n")
		}
	}
	for n := 0; n < len(ops); {
		if ops[n] == '=' {
			n++
			continue
		}
		// A hunk: from diffContext lines before this change to diffContext
		// after the last change within 2*diffContext of the one before it.
		start := n - diffContext
		if start < 0 {
			start = 0
		}
		end := n
		for {
			for end < len(ops) && ops[end] != '=' {
				end++
			}
			next := end
			for next < len(ops) && ops[next] == '=' {
				next++
			}
			if next < len(ops) && next-end <= 2*diffContext {
				end = next
				continue
			}
			break
		}
		stop := end + diffContext
		if stop > len(ops) {
			stop = len(ops)
		}
		oldStart, newStart := at[start].i, at[start].j
		oldLen, newLen := at[stop].i-oldStart, at[stop].j-newStart
		fmt.Fprintf(&sb, "@@ -%s +%s @@\n", hunkRange(oldStart, oldLen), hunkRange(newStart, newLen))
		for k := start; k < stop; k++ {
			switch ops[k] {
			case '=':
				writeLine(' ', a[at[k].i])
			case '-':
				writeLine('-', a[at[k].i])
			case '+':
				writeLine('+', b[at[k].j])
			}
		}
		n = stop
	}
	return sb.String()
}

// hunkRange is one side of a hunk header, as `diff -u` writes it: the first
// line (1-based) and the count, the count left out when it is 1, and the
// line before when the range is empty.
func hunkRange(start, length int) string {
	switch length {
	case 0:
		return strconv.Itoa(start) + ",0"
	case 1:
		return strconv.Itoa(start + 1)
	default:
		return strconv.Itoa(start+1) + "," + strconv.Itoa(length)
	}
}

// hunkLine is one line of a hunk: its kind (' ', '-' or '+'), its text
// without the line end, and whether the line has none (the last line of a
// text that does not end in a newline).
type hunkLine struct {
	kind  byte
	text  string
	noEOL bool
}

type hunk struct {
	oldStart, oldLen int
	newStart, newLen int
	lines            []hunkLine
}

// parseUnifiedDiff reads the hunks of a unified diff. Lines before the first
// hunk (the file names, anything a tool wrote above them) are skipped.
func parseUnifiedDiff(diff string) ([]hunk, error) {
	lines := strings.Split(diff, "\n")
	var hunks []hunk
	for i := 0; i < len(lines); {
		if !strings.HasPrefix(lines[i], "@@ ") {
			i++
			continue
		}
		header := lines[i]
		h, err := parseHunkHeader(header)
		if err != nil {
			return nil, err
		}
		i++
		oldSeen, newSeen := 0, 0
		for oldSeen < h.oldLen || newSeen < h.newLen {
			if i >= len(lines) {
				return nil, fmt.Errorf("hunk %q ends early", header)
			}
			l := lines[i]
			i++
			if strings.HasPrefix(l, "\\") {
				markNoEOL(&h)
				continue
			}
			kind := byte(' ')
			text := ""
			if l != "" { // an empty line is an empty context line, as patch reads it
				kind, text = l[0], l[1:]
			}
			switch kind {
			case ' ':
				oldSeen++
				newSeen++
			case '-':
				oldSeen++
			case '+':
				newSeen++
			default:
				return nil, fmt.Errorf("unexpected line in hunk: %q", l)
			}
			if oldSeen > h.oldLen || newSeen > h.newLen {
				return nil, fmt.Errorf("hunk holds more lines than its header says")
			}
			h.lines = append(h.lines, hunkLine{kind: kind, text: text})
		}
		// The marker for the hunk's last line follows it.
		for i < len(lines) && strings.HasPrefix(lines[i], "\\") {
			markNoEOL(&h)
			i++
		}
		hunks = append(hunks, h)
	}
	if len(hunks) == 0 && strings.TrimSpace(diff) != "" {
		// As `patch` refuses it ("only garbage was found"): text that is not
		// a diff is not an empty change.
		return nil, fmt.Errorf("no hunks in the diff")
	}
	return hunks, nil
}

func markNoEOL(h *hunk) {
	if n := len(h.lines); n > 0 {
		h.lines[n-1].noEOL = true
	}
}

func parseHunkHeader(line string) (hunk, error) {
	var h hunk
	rest := strings.TrimPrefix(line, "@@ ")
	end := strings.Index(rest, " @@")
	if end < 0 {
		return h, fmt.Errorf("malformed hunk header %q", line)
	}
	parts := strings.Fields(rest[:end])
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "-") || !strings.HasPrefix(parts[1], "+") {
		return h, fmt.Errorf("malformed hunk header %q", line)
	}
	var err error
	if h.oldStart, h.oldLen, err = parseRange(parts[0][1:]); err != nil {
		return h, fmt.Errorf("malformed hunk header %q", line)
	}
	if h.newStart, h.newLen, err = parseRange(parts[1][1:]); err != nil {
		return h, fmt.Errorf("malformed hunk header %q", line)
	}
	return h, nil
}

func parseRange(s string) (start, length int, err error) {
	length = 1
	if c := strings.IndexByte(s, ','); c >= 0 {
		if length, err = strconv.Atoi(s[c+1:]); err != nil || length < 0 {
			return 0, 0, fmt.Errorf("bad range")
		}
		s = s[:c]
	}
	if start, err = strconv.Atoi(s); err != nil || start < 0 {
		return 0, 0, fmt.Errorf("bad range")
	}
	return start, length, nil
}

// maxFuzz is how many context lines at each end of a hunk may be ignored to
// place it, as `patch` does by default.
const maxFuzz = 2

// applyUnifiedDiff applies diff to content, or undoes it when reverse is set.
//
// A hunk is placed where its header says, else at the nearest place its lines
// match, else with up to maxFuzz context lines at each end ignored: as
// `patch` places one. A line's end is not compared, so a text that lost or
// gained its last newline still takes the diff; the result is the diff's own
// lines, and the caller checks the result against the version's hash.
func applyUnifiedDiff(content, diff string, reverse bool) (string, error) {
	hunks, err := parseUnifiedDiff(diff)
	if err != nil {
		return "", err
	}
	src := splitLines(content)
	var out strings.Builder
	cursor, offset := 0, 0
	for hi, h := range hunks {
		from, to := byte('-'), byte('+')
		start := h.oldStart
		length := h.oldLen
		if reverse {
			from, to = to, from
			start, length = h.newStart, h.newLen
		}
		// The 0-based line the hunk's text begins at.
		base := start - 1
		if length == 0 {
			base = start
		}
		placed := false
		for fuzz := 0; fuzz <= maxFuzz && !placed; fuzz++ {
			lines := trimContext(h.lines, fuzz)
			if lines == nil {
				continue
			}
			lead := leadingContext(h.lines) - leadingContext(lines)
			var old []hunkLine
			for _, l := range lines {
				if l.kind == ' ' || l.kind == from {
					old = append(old, l)
				}
			}
			pos, ok := placeHunk(src, old, base+lead+offset, cursor)
			if !ok {
				continue
			}
			for _, l := range src[cursor:pos] {
				out.WriteString(l)
			}
			for _, l := range lines {
				if l.kind == ' ' || l.kind == to {
					out.WriteString(l.text)
					if !l.noEOL {
						out.WriteByte('\n')
					}
				}
			}
			cursor = pos + len(old)
			offset = pos - (base + lead)
			placed = true
		}
		if !placed {
			return "", fmt.Errorf("hunk %d of %d does not apply", hi+1, len(hunks))
		}
	}
	for _, l := range src[cursor:] {
		out.WriteString(l)
	}
	return out.String(), nil
}

func leadingContext(lines []hunkLine) int {
	n := 0
	for n < len(lines) && lines[n].kind == ' ' {
		n++
	}
	return n
}

// trimContext drops up to fuzz context lines from each end of a hunk, or is
// nil when fuzz > 0 and there is no context left to drop.
func trimContext(lines []hunkLine, fuzz int) []hunkLine {
	if fuzz == 0 {
		return lines
	}
	lead := leadingContext(lines)
	trail := 0
	for trail < len(lines)-lead && lines[len(lines)-1-trail].kind == ' ' {
		trail++
	}
	dropLead, dropTrail := min(fuzz, lead), min(fuzz, trail)
	if dropLead < fuzz && dropTrail < fuzz {
		return nil // no more to drop than at the fuzz before
	}
	return lines[dropLead : len(lines)-dropTrail]
}

// placeHunk is where old's lines stand in src, at or after cursor: at want
// if they match there, else at the nearest place they do.
func placeHunk(src []string, old []hunkLine, want, cursor int) (int, bool) {
	fits := func(p int) bool {
		if p < cursor || p+len(old) > len(src) {
			return false
		}
		for i, l := range old {
			if strings.TrimSuffix(src[p+i], "\n") != l.text {
				return false
			}
		}
		return true
	}
	if fits(want) {
		return want, true
	}
	for d := 1; want-d >= cursor || want+d <= len(src); d++ {
		if fits(want - d) {
			return want - d, true
		}
		if fits(want + d) {
			return want + d, true
		}
	}
	return 0, false
}
