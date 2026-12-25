package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// scene is a command that somebody types, and what it says.
type scene struct{ command, output string }

const (
	// Seconds. The last picture stays for a while, and then it starts again.
	perKey   = 0.045
	thinking = 0.7
	reading  = 2.6
	theEnd   = 7.0
)

// session draws a terminal where commands are typed one after the other. It is an SVG that moves by
// itself, so it is small, sharp, and made of text. Whoever asked their system for less motion sees the
// last picture.
func session(scenes []scene, t theme, columns int, title string) string {
	total := theEnd
	for _, s := range scenes {
		total += float64(utf8.RuneCountInString(s.command))*perKey + thinking + reading
	}
	var style, body strings.Builder
	add := func(b *strings.Builder, format string, args ...any) { _, _ = fmt.Fprintf(b, format+"\n", args...) }
	percent := func(seconds float64) string { return fmt.Sprintf("%.2f%%", 100*seconds/total) }

	now, y := 0.4, 0
	for i, s := range scenes {
		keys := utf8.RuneCountInString(s.command)
		typed := now + float64(keys)*perKey
		shown := typed + thinking

		add(&body, `<g class="s%d">%s</g>`, i, drawRow("\x1b[38;2;232;69;44m❯\x1b[0m "+s.command, y, t))
		// What was not typed yet is under a cover, which gets shorter one key at a time.
		add(&body, `<rect class="c%d" x="%d" y="%d" width="%d" height="%d" fill="%s" transform-origin="%d 0"/>`,
			i, margin+2*cell, top(y), keys*cell+2, line, t.background, margin+2*cell+keys*cell+2)
		add(&style, `.s%d{animation:s%[1]d %.1[2]fs infinite}@keyframes s%[1]d{0%%,%[3]s{opacity:0}%[4]s,100%%{opacity:1}}`, i, total, percent(now-0.3), percent(now-0.29))
		add(&style, `.c%d{transform:scaleX(0);animation:c%[1]d %.1[2]fs infinite}@keyframes c%[1]d{0%%,%[3]s{transform:scaleX(1);animation-timing-function:steps(%[4]d,end)}%[5]s,100%%{transform:scaleX(0)}}`,
			i, total, percent(now), keys, percent(typed))
		y++

		add(&body, `<g class="o%d">`, i)
		for row := range strings.SplitSeq(strings.Trim(s.output, "\n"), "\n") {
			add(&body, "%s", drawRow(row, y, t))
			y++
		}
		add(&body, "</g>")
		add(&style, `.o%d{animation:o%[1]d %.1[2]fs infinite}@keyframes o%[1]d{0%%,%[3]s{opacity:0}%[4]s,100%%{opacity:1}}`, i, total, percent(shown), percent(shown+0.01))
		y++
		now = shown + reading
	}
	moves := "<style>\n@media (prefers-reduced-motion:no-preference){\n" + style.String() + "}\n@media (prefers-reduced-motion:reduce){rect[class]{display:none}}\n</style>\n"
	return window(y-1, t, columns, title, "The last customers of a shop, a copy made by mujina, and the same customers in the copy", moves+body.String())
}
