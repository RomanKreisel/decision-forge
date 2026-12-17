package ops

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

func printTable(w io.Writer, headers []string, rows [][]string, colorizers map[int]func(string) string, headerColorizer func(string) string, useColor bool) {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, row := range rows {
		for i, cell := range row {
			if c := utf8.RuneCountInString(cell); c > widths[i] {
				widths[i] = c
			}
		}
	}

	paddedHeaders := make([]string, len(headers))
	for i, h := range headers {
		paddedHeaders[i] = padRight(h, widths[i])
	}
	paddedRows := make([][]string, len(rows))
	for r, row := range rows {
		paddedRows[r] = make([]string, len(row))
		for i, cell := range row {
			paddedRows[r][i] = padRight(cell, widths[i])
		}
	}

	if useColor {
		if headerColorizer != nil {
			for i, h := range paddedHeaders {
				paddedHeaders[i] = headerColorizer(h)
			}
		}
		for r := range paddedRows {
			for i, cz := range colorizers {
				if cz != nil && i < len(paddedRows[r]) {
					paddedRows[r][i] = cz(paddedRows[r][i])
				}
			}
		}
	}

	for i, h := range paddedHeaders {
		fmt.Fprint(w, h)
		if i < len(paddedHeaders)-1 {
			fmt.Fprint(w, "  ")
		}
	}
	fmt.Fprintln(w)
	for _, row := range paddedRows {
		for i, cell := range row {
			fmt.Fprint(w, cell)
			if i < len(row)-1 {
				fmt.Fprint(w, "  ")
			}
		}
		fmt.Fprintln(w)
	}
}

func padRight(s string, width int) string {
	runeCount := utf8.RuneCountInString(s)
	if runeCount >= width {
		return s
	}
	return s + strings.Repeat(" ", width-runeCount)
}
