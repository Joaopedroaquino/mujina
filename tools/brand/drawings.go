package main

import (
	"fmt"
	"strings"
)

// vermilion is the only colour. There is one red thing in each picture.
const vermilion = "#E8452C"

const mono = "ui-monospace, 'SF Mono', Menlo, Consolas, 'DejaVu Sans Mono', monospace"

type theme struct{ name, background, text, dim string }

var (
	dark  = theme{"dark", "#0A0A0B", "#ECEDEF", "#868C96"}
	light = theme{"light", "#FFFFFF", "#15171B", "#666C76"}
)

func svg(width, height int, label, body string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %[1]d %[2]d" width="%[1]d" height="%[2]d" role="img" aria-label="%[3]s">
%[4]s
</svg>
`, width, height, escape(label), body)
}

func text(x, y, size int, weight, fill, content string) string {
	return fmt.Sprintf(`<text x="%d" y="%d" font-family="%s" font-size="%d" font-weight="%s" fill="%s">%s</text>`, x, y, mono, size, weight, fill, escape(content))
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// head is a badger from the front. The stripes are holes, so they take the colour of what is behind:
// a badger is dark where its eyes are, and here there is nothing else to see.
const (
	head = "M256 96C300 96 332 104 356 122C362 96 384 82 406 88C432 96 438 126 424 150C418 160 410 167 402 171" +
		"C424 214 416 268 376 306C342 338 322 366 306 392C292 414 276 422 256 422S220 414 206 392" +
		"C190 366 170 338 136 306C96 268 88 214 110 171C102 167 94 160 88 150C74 126 80 96 106 88C128 82 150 96 156 122C180 104 212 96 256 96Z"
	stripes = "M202 124C224 176 236 250 232 344C230 356 218 356 213 345C196 300 152 280 142 232C134 190 160 146 202 124Z" +
		"M310 124C288 176 276 250 280 344C282 356 294 356 299 345C316 300 360 280 370 232C378 190 352 146 310 124Z"
)

func badger(t theme) string {
	nose := fmt.Sprintf(`<path fill="%s" d="M256 368C278 368 292 376 292 390C292 408 272 424 256 424S220 408 220 390C220 376 234 368 256 368Z"/>`, vermilion)
	if t == light {
		return fmt.Sprintf(`<path fill="#FFFFFF" stroke="%[1]s" stroke-width="11" stroke-linejoin="round" d="%[2]s"/><path fill="%[1]s" d="%[3]s"/>%[4]s`, t.text, head, stripes, nose)
	}
	return fmt.Sprintf(`<path fill="%s" fill-rule="evenodd" d="%s"/>%s`, t.text, head+stripes, nose)
}

// dressed is the logo: a mujina that is halfway into being somebody. Drawn on 512 by 512.
func dressed(t theme) string {
	return fmt.Sprintf(`<g fill="none" stroke="%s" stroke-width="11" stroke-linecap="round" stroke-linejoin="round">
<path d="M204 338C142 354 98 398 82 486M308 338C370 354 414 398 430 486"/>
<path d="M204 338C214 396 240 448 282 486M308 338C304 392 290 428 264 456"/>
<path d="M150 426C146 444 144 466 144 486M362 426C366 444 368 466 368 486"/>
</g>
<g transform="translate(26 -48) scale(.9)">%s</g>`, t.text, badger(t))
}

// letters is the name, 540 wide, with the letters 100 high. The dots of the "j" and the "i" are the
// only eyes in the picture.
func letters(ink string) string {
	return fmt.Sprintf(`<g fill="none" stroke="%[1]s" stroke-width="15" stroke-linecap="round" stroke-linejoin="round">`+
		`<path d="M0 100V28a28 28 0 0 1 56 0V100M56 28a28 28 0 0 1 56 0V100M152 0V62a38 38 0 0 0 76 0V0M278 0V110a26 26 0 0 1-26 26M320 0V100M362 100V38a38 38 0 0 1 76 0V100M554 100V38a38 38 0 0 0-76 0V62a38 38 0 0 0 76 0"/>`+
		`<g fill="%[1]s" stroke="none"><circle cx="278" cy="-34" r="11"/><circle cx="320" cy="-34" r="11"/></g></g>`, ink)
}

func icon(t theme) string {
	return svg(512, 512, "mujina", fmt.Sprintf(`<rect width="512" height="512" fill="%s"/>
<g transform="translate(26 26) scale(.9)">%s</g>`, t.background, badger(t)))
}

func logo(t theme) string {
	return svg(690, 260, "mujina, a badger in a kimono, with no eyes",
		fmt.Sprintf(`<g transform="translate(-18 4) scale(.5)">%s</g>
<g transform="translate(250 112) scale(.74)">%s</g>`, dressed(t), letters(t.text)))
}

func social(t theme) string {
	return svg(1280, 640, "mujina. Looks like your users. Has no face.", strings.Join([]string{
		fmt.Sprintf(`<rect width="1280" height="640" fill="%s"/>`, t.background),
		fmt.Sprintf(`<g transform="translate(76 70)">%s</g>`, dressed(t)),
		fmt.Sprintf(`<g transform="translate(640 214)">%s</g>`, letters(t.text)),
		text(632, 414, 30, "700", t.text, "Looks like your users."),
		text(632, 454, 30, "700", t.text, "Has no face."),
		text(632, 500, 19, "400", t.dim, "A small copy of your Postgres, with nobody in it."),
	}, "\n"))
}
