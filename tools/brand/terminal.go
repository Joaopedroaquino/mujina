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
	var body strings.Builder
	for y, row := range rows {
		body.WriteString(drawRow(row, y, t) + "\n")
	}
	return window(len(rows), t, columns, title, title, body.String())
}

func window(rows int, t theme, columns int, title, label, body string) string {
	width, height := columns*cell+margin*2, rows*line+margin*2+bar
	return svg(width, height, label, fmt.Sprintf(`<rect x=".5" y=".5" width="%d" height="%d" rx="10" fill="%s" stroke="%[4]s" stroke-opacity=".35"/>
<text x="%d" y="25" font-family="%s" font-size="13" fill="%[4]s">%[7]s</text>
<path d="M0 %[8]d H%[9]d" stroke="%[4]s" stroke-opacity=".25"/>
<g font-family="%[6]s" font-size="15">
%[10]s</g>`, width-1, height-1, t.background, t.dim, margin, mono, escape(title), bar, width, body))
}

func top(row int) int { return bar + margin + row*line }

// drawRow draws a line with its colours.
func drawRow(row string, y int, t theme) string {
	var out strings.Builder
	column := 0
	fill, weight := t.text, "400"
	for from := 0; from <= len(row); {
		end, next, code := len(row), len(row)+1, ""
		if at := colour.FindStringSubmatchIndex(row[from:]); at != nil {
			end, next, code = from+at[0], from+at[1], row[from+at[2]:from+at[3]]
		}
		out.WriteString(words(row[from:end], top(y), column, fill, weight))
		column += utf8.RuneCountInString(row[from:end])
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
	return out.String()
}

// words draws text in one colour. Blocks are drawn as shapes, because fonts leave spaces between them.
func words(s string, y, column int, fill, weight string) string {
	var out strings.Builder
	at := func(i int) int { return margin + (column+utf8.RuneCountInString(s[:i]))*cell }
	for i, c := range s {
		half, tall := map[rune]int{'▄': line / 2}[c], map[rune]int{'█': line, '▄': line - line/2, '▀': line / 2}[c]
		if tall > 0 {
			_, _ = fmt.Fprintf(&out, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s" shape-rendering="crispEdges"/>`, at(i), y+half, cell, tall, fill)
		}
	}
	// Each word goes in its own place, because SVG joins spaces.
	for _, w := range word.FindAllStringIndex(s, -1) {
		one := s[w[0]:w[1]]
		if strings.ContainsAny(one, "▄█▀") {
			continue
		}
		_, _ = fmt.Fprintf(&out, `<text x="%d" y="%d" textLength="%d" fill="%s" font-weight="%s">%s</text>`,
			at(w[0]), y+14, utf8.RuneCountInString(one)*cell, fill, weight, escape(one))
	}
	return out.String()
}
