package helm

import "strings"

// UnifiedDiff computes a clean 3-line-context unified diff between oldText and newText.
func UnifiedDiff(oldLabel, newLabel, oldText, newText string) string {
	if oldText == newText {
		return "(no differences)"
	}
	a := splitLines(oldText)
	b := splitLines(newText)

	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]

	type editOp struct {
		kind byte // ' ', '-', '+'
		line string
	}
	var ops []editOp
	for i := 0; i < prefix; i++ {
		ops = append(ops, editOp{' ', a[i]})
	}

	if len(midA)*len(midB) <= 4_000_000 {
		m, n := len(midA), len(midB)
		dp := make([][]int, m+1)
		for i := range dp {
			dp[i] = make([]int, n+1)
		}
		for i := m - 1; i >= 0; i-- {
			for j := n - 1; j >= 0; j-- {
				if midA[i] == midB[j] {
					dp[i][j] = dp[i+1][j+1] + 1
				} else if dp[i+1][j] >= dp[i+1][j+1] {
					dp[i][j] = dp[i+1][j]
				} else {
					dp[i][j] = dp[i][j+1]
				}
			}
		}
		i, j := 0, 0
		for i < m && j < n {
			if midA[i] == midB[j] {
				ops = append(ops, editOp{' ', midA[i]})
				i++
				j++
			} else if dp[i+1][j] >= dp[i][j+1] {
				ops = append(ops, editOp{'-', midA[i]})
				i++
			} else {
				ops = append(ops, editOp{'+', midB[j]})
				j++
			}
		}
		for ; i < m; i++ {
			ops = append(ops, editOp{'-', midA[i]})
		}
		for ; j < n; j++ {
			ops = append(ops, editOp{'+', midB[j]})
		}
	} else {
		for _, l := range midA {
			ops = append(ops, editOp{'-', l})
		}
		for _, l := range midB {
			ops = append(ops, editOp{'+', l})
		}
	}

	for i := len(a) - suffix; i < len(a); i++ {
		ops = append(ops, editOp{' ', a[i]})
	}

	const ctxLines = 3
	keep := make([]bool, len(ops))
	for idx, op := range ops {
		if op.kind != ' ' {
			lo := max(idx-ctxLines, 0)
			hi := min(idx+ctxLines, len(ops)-1)
			for k := lo; k <= hi; k++ {
				keep[k] = true
			}
		}
	}

	var buf strings.Builder
	buf.WriteString("--- " + oldLabel + "\n")
	buf.WriteString("+++ " + newLabel + "\n")
	inGap := false
	for idx, op := range ops {
		if !keep[idx] {
			inGap = true
			continue
		}
		if inGap {
			buf.WriteString("@@ ... @@\n")
			inGap = false
		}
		buf.WriteByte(op.kind)
		buf.WriteString(op.line)
		buf.WriteByte('\n')
	}
	return buf.String()
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
