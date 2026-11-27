package aimark

import "slices"

// maxEdits is the most insertions and deletions the Myers search looks for in one file. A file changed more than that
// is shown as every old line removed and every new line added, so one huge file never holds the server's memory.
const maxEdits = 2000

// edit is one line of a file diff: '+' added, '-' removed or ' ' kept.
type edit struct {
	op   byte
	text string
}

// lineDiff is the shortest line diff between a and b (Myers, "An O(ND) Difference Algorithm and Its Variations",
// 1986), written by hand on the standard library. The common head and tail are kept out of the search.
func lineDiff(a, b []string) []edit {
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	tail := 0
	for tail < len(a)-head && tail < len(b)-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	out := make([]edit, 0, len(a)+len(b))
	for _, line := range a[:head] {
		out = append(out, edit{op: ' ', text: line})
	}
	middleA, middleB := a[head:len(a)-tail], b[head:len(b)-tail]
	middle, ok := myers(middleA, middleB)
	if !ok {
		middle = replaced(middleA, middleB)
	}
	out = append(out, middle...)
	for _, line := range a[len(a)-tail:] {
		out = append(out, edit{op: ' ', text: line})
	}
	return out
}

// replaced is the diff that removes every line of a and adds every line of b.
func replaced(a, b []string) []edit {
	out := make([]edit, 0, len(a)+len(b))
	for _, line := range a {
		out = append(out, edit{op: '-', text: line})
	}
	for _, line := range b {
		out = append(out, edit{op: '+', text: line})
	}
	return out
}

// myers runs the greedy forward search for the furthest reaching path of each edit count d and walks the kept
// frontiers back. It gives false when the two need more than maxEdits edits. Each frontier is kept only over the
// diagonals it can reach, -d-1 to d+1, so the memory is O(d squared) rather than O(d times the file length).
func myers(a, b []string) ([]edit, bool) {
	n, m := len(a), len(b)
	if n+m == 0 {
		return nil, true
	}
	limit := min(n+m, maxEdits)
	offset := limit + 1
	v := make([]int, 2*limit+3)
	var trace [][]int
	for d := 0; d <= limit; d++ {
		trace = append(trace, slices.Clone(v[offset-d-1:offset+d+2]))
		for k := -d; k <= d; k += 2 {
			if furthest(v, offset, k, d, a, b) {
				return walkBack(trace, a, b), true
			}
		}
	}
	return nil, false
}

// furthest moves diagonal k of frontier v as far as one more edit and the snake after it reach, and reports whether
// it reached the end of both files.
func furthest(v []int, offset, k, d int, a, b []string) bool {
	var x int
	if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
		x = v[offset+k+1]
	} else {
		x = v[offset+k-1] + 1
	}
	y := x - k
	for x < len(a) && y < len(b) && a[x] == b[y] {
		x, y = x+1, y+1
	}
	v[offset+k] = x
	return x >= len(a) && y >= len(b)
}

// walkBack follows the kept frontiers from the end of both files to the start and gives the edits in order.
func walkBack(trace [][]int, a, b []string) []edit {
	x, y := len(a), len(b)
	var out []edit
	for d := len(trace) - 1; d >= 0; d-- {
		frontier := trace[d]
		at := func(k int) int { return frontier[k+d+1] }
		k := x - y
		previous := k - 1
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			previous = k + 1
		}
		px := at(previous)
		py := px - previous
		for x > px && y > py {
			out = append(out, edit{op: ' ', text: a[x-1]})
			x, y = x-1, y-1
		}
		if d > 0 {
			if x == px {
				out = append(out, edit{op: '+', text: b[y-1]})
			} else {
				out = append(out, edit{op: '-', text: a[x-1]})
			}
		}
		x, y = px, py
	}
	slices.Reverse(out)
	return out
}
