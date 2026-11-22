package replay

import (
	"bytes"
	"encoding/json"
	"strings"
)

// same says whether two outputs are the same JSON value, whatever their spacing and key order.
func same(a, b json.RawMessage) bool {
	return bytes.Equal(canonical(a), canonical(b))
}

func canonical(raw json.RawMessage) []byte {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return raw
	}
	out, _ := json.MarshalIndent(value, "", "  ")
	return out
}

// difference gives the exact difference of one case: its run, then each line taken away with "- " and each line
// added with "+ ", lines alike on both sides left out. Two equal outputs give nothing.
func difference(run string, before, after json.RawMessage) string {
	if same(before, after) {
		return ""
	}
	old := strings.Split(string(canonical(before)), "\n")
	young := strings.Split(string(canonical(after)), "\n")
	var out strings.Builder
	out.WriteString("run " + run + "\n")
	for _, line := range lineDiff(old, young) {
		out.WriteString(line + "\n")
	}
	return out.String()
}

// lineDiff walks the longest common run of lines of a and b and gives the lines only a has as "- " and the lines
// only b has as "+ ".
func lineDiff(a, b []string) []string {
	common := commonTable(a, b)
	lines := []string{}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			i, j = i+1, j+1
		case common[i+1][j] >= common[i][j+1]:
			lines = append(lines, "- "+a[i])
			i++
		default:
			lines = append(lines, "+ "+b[j])
			j++
		}
	}
	for ; i < len(a); i++ {
		lines = append(lines, "- "+a[i])
	}
	for ; j < len(b); j++ {
		lines = append(lines, "+ "+b[j])
	}
	return lines
}

func commonTable(a, b []string) [][]int {
	table := make([][]int, len(a)+1)
	for i := range table {
		table[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else {
				table[i][j] = max(table[i+1][j], table[i][j+1])
			}
		}
	}
	return table
}
