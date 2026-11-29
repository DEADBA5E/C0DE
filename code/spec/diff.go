package spec

import (
	"bytes"
	"fmt"
	"strings"
)

const diffContext = 3

type diffOp struct {
	kind byte
	new  int
	old  int
	text string
}

func Diff(oldName, newName string, old, new []byte, section func(lines []string, i int) string) []byte {
	if bytes.Equal(old, new) {
		return nil
	}
	a, b := splitLines(old), splitLines(new)
	ops := diffOps(a, b)
	var out bytes.Buffer
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", oldName, newName)
	for i := 0; i < len(ops); {
		if ops[i].kind == ' ' {
			i++
			continue
		}
		end := i
		for j := i + 1; j < len(ops) && j-end <= 2*diffContext+1; j++ {
			if ops[j].kind != ' ' {
				end = j
			}
		}
		start, stop := max(0, i-diffContext), min(len(ops), end+diffContext+1)
		hunk := ops[start:stop]
		var oldCount, newCount int
		for _, op := range hunk {
			if op.kind != '+' {
				oldCount++
			}
			if op.kind != '-' {
				newCount++
			}
		}
		fmt.Fprintf(&out, "@@ -%s +%s @@", hunkRange(hunk[0].old, oldCount), hunkRange(hunk[0].new, newCount))
		if section != nil {
			first := ops[i]
			lines, index := b, first.new
			if first.kind == '-' {
				lines, index = a, first.old
			}
			if label := section(lines, index); label != "" {
				out.WriteString(" " + label)
			}
		}
		out.WriteByte('\n')
		for _, op := range hunk {
			out.WriteByte(op.kind)
			out.WriteString(op.text)
			if !strings.HasSuffix(op.text, "\n") {
				out.WriteString("\n\\ No newline at end of file\n")
			}
		}
		i = stop
	}
	return out.Bytes()
}

func hunkRange(start, count int) string {
	if count == 0 {
		return fmt.Sprintf("%d,0", start)
	}
	if count == 1 {
		return fmt.Sprintf("%d", start+1)
	}
	return fmt.Sprintf("%d,%d", start+1, count)
}

func splitLines(data []byte) []string {
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func diffOps(a, b []string) []diffOp {
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			ops = append(ops, diffOp{kind: ' ', new: j, old: i, text: a[i]})
			i, j = i+1, j+1
		case j < len(b) && (i == len(a) || lcs[i][j+1] > lcs[i+1][j]):
			ops = append(ops, diffOp{kind: '+', new: j, old: i, text: b[j]})
			j++
		default:
			ops = append(ops, diffOp{kind: '-', new: j, old: i, text: a[i]})
			i++
		}
	}
	return ops
}
