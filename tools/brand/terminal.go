package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	cell   = 9
	line   = 19
	margin = 26
	bar    = 38
)

var (
	colour = regexp.MustCompile(`\x1b\[([0-9;]*)m`)
	word   = regexp.MustCompile(`\S+`)
)

// terminal draws what a terminal shows, one cell at a time, so that every column is in line whatever
// the font.
func terminal(output string, t theme, columns int, title string) string {
	rows := strings.Split(strings.Trim(output, "\n"), "\n")
	width, height := columns*cell+margin*2, len(rows)*line+margin*2+bar
	var out strings.Builder
	write := func(format string, args ...any) { _, _ = fmt.Fprintf(&out, format, args...) }
	write(`<rect x=".5" y=".5" width="%d" height="%d" rx="10" fill="%s" stroke="%s" stroke-opacity=".35"/>`+"\n", width-1, height-1, t.background, t.dim)
	write(`<text x="%d" y="25" font-family="%s" font-size="13" fill="%s">%s</text>`+"\n", margin, mono, t.dim, escape(title))
	write(`<path d="M0 %d H%d" stroke="%s" stroke-opacity=".25"/>`+"\n", bar, width, t.dim)
	write(`<g font-family="%s" font-size="15">`+"\n", mono)
	for y, row := range rows {
		top, column := bar+margin+y*line, 0
		fill, weight := t.text, "400"
		for from := 0; from <= len(row); {
			end, next := len(row), len(row)+1
			code := ""
			if at := colour.FindStringSubmatchIndex(row[from:]); at != nil {
				end, next, code = from+at[0], from+at[1], row[from+at[2]:from+at[3]]
			}
			column += words(write, row[from:end], top, column, fill, weight)
			switch {
			case code == "0":
				fill, weight = t.text, "400"
			case code == "1":
				weight = "700"
			case code == "2":
				fill = t.dim
			case strings.HasPrefix(code, "38;2;"):
				fill = "rgb(" + strings.ReplaceAll(strings.TrimPrefix(code, "38;2;"), ";", " ") + ")"
			}
			from = next
		}
		write("\n")
	}
	write("</g>")
	return svg(width, height, title, out.String())
}

// words draws text in one colour, and returns how many cells it took. Blocks are drawn as shapes,
// because fonts leave spaces between them.
func words(write func(string, ...any), s string, top, column int, fill, weight string) int {
	at := func(i int) int { return margin + (column+utf8.RuneCountInString(s[:i]))*cell }
	for i, c := range s {
		half, tall := map[rune]int{'▄': line / 2}[c], map[rune]int{'█': line, '▄': line - line/2, '▀': line / 2}[c]
		if tall > 0 {
			write(`<rect x="%d" y="%d" width="%d" height="%d" fill="%s" shape-rendering="crispEdges"/>`, at(i), top+half, cell, tall, fill)
		}
	}
	// Each word goes in its own place, because SVG joins spaces.
	for _, w := range word.FindAllStringIndex(s, -1) {
		one := s[w[0]:w[1]]
		if strings.ContainsAny(one, "▄█▀") {
			continue
		}
		write(`<text x="%d" y="%d" textLength="%d" fill="%s" font-weight="%s">%s</text>`, at(w[0]), top+14, utf8.RuneCountInString(one)*cell, fill, weight, escape(one))
	}
	return utf8.RuneCountInString(s)
}
