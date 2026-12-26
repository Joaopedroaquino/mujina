package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Joaopedroaquino/mujina/internal/copier"
	"github.com/Joaopedroaquino/mujina/internal/judge"
	"github.com/Joaopedroaquino/mujina/internal/mask"
	"github.com/Joaopedroaquino/mujina/internal/pick"
	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// paint colours words, when there is somebody to see them.
type paint struct{ on bool }

func (p paint) with(code, s string) string {
	if !p.on || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p paint) bold(s string) string { return p.with("1", s) }
func (p paint) dim(s string) string  { return p.with("2", s) }

// red is the vermilion of docs/brand.md. There is only one red thing at a time.
func (p paint) red(s string) string { return p.with("38;2;232;69;44", s) }

func welcome(p paint) string {
	return strings.Join([]string{
		"   ██▄▄   ▄▄██",
		"   ▄█▀▀███▀▀█▄",
		"   ▀█▄ ▀█▀ ▄█▀   " + p.bold("mujina") + " " + p.dim(version()),
		"     █▄ █ ▄█     " + tagline,
		"       " + p.red("▀█▀"),
	}, "\n")
}

type report struct {
	paint    paint
	from, to string
	rules    string
	plan     *copier.Plan
	start    []pick.Start
	result   *copier.Result
	took     time.Duration
}

func (r *report) write(out io.Writer, asJSON bool, text func(io.Writer) error) error {
	if !asJSON {
		return text(out)
	}
	e := json.NewEncoder(out)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	return e.Encode(r.data())
}

// incomplete says that something of the schema is missing. A check that only holds for new rows is
// not missing.
func (r *report) incomplete() bool {
	return slices.ContainsFunc(r.result.Problems, func(p schema.Problem) bool { return p.Step.Kind != "CHECK" })
}

// lines collects what to write, and writes it at once.
type lines struct{ strings.Builder }

func (l *lines) add(format string, args ...any) { _, _ = fmt.Fprintf(l, format+"\n", args...) }

func (r *report) look(out io.Writer) error {
	var l lines
	l.add("\n%s\n", welcome(r.paint))
	for _, t := range r.plan.Database.Tables {
		l.add("  %s  %s", r.paint.bold(t.String()), r.paint.dim(estimate(t.Rows)))
		wide := 0
		for _, c := range t.Columns {
			wide = max(wide, utf8.RuneCountInString(c.Name))
		}
		for i, c := range t.Columns {
			v := r.plan.Verdicts[t][i]
			l.add("    %s%s  %s  %s", c.Name, strings.Repeat(" ", wide-utf8.RuneCountInString(c.Name)), r.word(v), r.paint.dim(v.Reason))
		}
		l.add("")
	}
	hidden, all := r.count()
	l.add("  %s of %s would be hidden. Nothing was changed.", count(hidden, "column"), number(all))
	l.add("  %s\n", r.paint.dim("If one is wrong, use --keep or --hide, or write it in "+defaultRules+"."))
	_, err := io.WriteString(out, l.String())
	return err
}

func (r *report) word(v judge.Verdict) string {
	switch v.Action {
	case mask.Undecided:
		return r.paint.red("you decide")
	case mask.Listed, mask.Short, mask.Keep:
		return "readable  "
	case mask.Computed:
		return "computed  "
	}
	return "hidden    "
}

func (r *report) count() (hidden, all int) {
	for _, verdicts := range r.plan.Verdicts {
		for _, v := range verdicts {
			all++
			if v.Action.Hides() {
				hidden++
			}
		}
	}
	return hidden, all
}

func (r *report) copy(out io.Writer) error {
	var l lines
	rows, values, same := 0, 0, 0
	for _, t := range r.result.Tables {
		rows, values, same = rows+t.Rows, values+t.Hidden, same+t.Same
	}
	l.add("\n%s\n", welcome(r.paint))
	l.add("  %s was only read.", r.from)
	l.add("  %s has the copy: %s in %s, made in %s.\n", r.paint.bold(r.to), count(rows, "row"), count(len(r.result.Tables), "table"), r.took.Round(100*time.Millisecond))
	if len(r.start) > 0 {
		asked, them := r.asked()
		l.add("  It has %s, what points to %s, and what all of that needs.\n", asked, them)
	}
	hidden, all := r.count()
	l.add("  %s hidden, in %s of %s.", count(values, "value"), number(hidden), count(all, "column"))
	if same > 0 {
		l.add("  %s had nothing to hide, like a zero or a dash.", count(same, "value"))
	}
	r.readable(&l)
	r.limits(&l)
	r.problems(&l)
	last := "It is hard to say who is who in the copy. It is not impossible, so do not publish it."
	if len(r.start) > 0 {
		last = "You chose these rows, so you know whose they are. Do not share this copy."
	}
	l.add("\n  %s\n", r.paint.dim(last))
	_, err := io.WriteString(out, l.String())
	return err
}

// asked says how many rows the copy starts from, and how to call them. The values are not in it.
func (r *report) asked() (what, them string) {
	var tables []string
	all := 0
	rows := map[string]map[schema.Address]bool{}
	for _, one := range r.start {
		name := one.Table.String()
		if rows[name] == nil {
			tables, rows[name] = append(tables, name), map[schema.Address]bool{}
		}
		for _, a := range one.Rows {
			rows[name][a] = true
		}
	}
	for i, name := range tables {
		tables[i] = count(len(rows[name]), "row") + " of " + name
		all += len(rows[name])
	}
	if them = "them"; all == 1 {
		them = "it"
	}
	return strings.Join(tables, " and "), them
}

// limits says what a copy that starts from some rows does not have, and what it has that is not theirs.
func (r *report) limits(l *lines) {
	var more, apart []string
	for _, t := range r.result.Tables {
		switch {
		case t.More:
			more = append(more, t.Table.String())
		case t.Apart && t.Rows > 0:
			apart = append(apart, t.Table.String())
		}
	}
	if len(more) > 0 {
		l.add("\n  %s\n    %s", r.paint.bold("There are more rows of these. --rows takes more"), r.paint.dim(some(more)))
	}
	if len(apart) > 0 {
		l.add("\n  %s\n    %s", r.paint.bold("No foreign key connects these, so their last rows came, whoever they belong to"), r.paint.dim(some(apart)))
	}
}

// shown is how many names are written in each list. "mujina look" and --json have them all.
const shown = 4

func some(names []string) string {
	s := strings.Join(names[:min(shown, len(names))], ", ")
	if more := len(names) - shown; more > 0 {
		s += fmt.Sprintf(" and %s more", number(more))
	}
	return s
}

// readable says what can still be read, which is what somebody has to check.
func (r *report) readable(l *lines) {
	var reasons []string
	columns := map[string][]string{}
	for t, i := range r.plan.Database.Columns() {
		v := r.plan.Verdicts[t][i]
		if v.Action.Hides() || v.Action == mask.Computed {
			continue
		}
		if columns[v.Reason] == nil {
			reasons = append(reasons, v.Reason)
		}
		columns[v.Reason] = append(columns[v.Reason], t.String()+"."+t.Columns[i].Name)
	}
	if len(reasons) == 0 {
		return
	}
	l.add("\n  %s", r.paint.bold("Still readable, and why"))
	for _, reason := range reasons {
		l.add("    %s\n      %s", reason, r.paint.dim(some(columns[reason])))
	}
}

func (r *report) problems(l *lines) {
	if len(r.result.Problems) > 0 {
		l.add("\n  %s", r.paint.bold("Not the same as in the source"))
		for _, p := range r.result.Problems {
			l.add("    %s %s\n      %s", strings.ToLower(p.Step.Kind), p.Step.Name, r.paint.dim(p.Err.Error()))
		}
	}
	if len(r.result.LeftOut) > 0 {
		l.add("\n  %s", r.paint.bold("Left out, because it leads to other servers"))
		for _, s := range r.result.LeftOut {
			l.add("    %s %s", strings.ToLower(s.Kind), s.Name)
		}
	}
}

// The report for programs. Names here do not change, because programs depend on them.
type (
	reportData struct {
		From     string        `json:"from"`
		To       string        `json:"to,omitempty"`
		Rules    string        `json:"rules,omitempty"`
		Seconds  float64       `json:"seconds,omitempty"`
		Only     []onlyData    `json:"only,omitempty"`
		Tables   []tableData   `json:"tables"`
		Problems []problemData `json:"problems,omitempty"`
		LeftOut  []problemData `json:"leftOut,omitempty"`
	}
	onlyData struct {
		Column string `json:"column"`
		Rows   int    `json:"rows"`
	}
	tableData struct {
		Name          string       `json:"name"`
		Rows          int64        `json:"rows"`
		Hidden        int          `json:"valuesHidden,omitempty"`
		NothingToHide int          `json:"valuesWithNothingToHide,omitempty"`
		More          bool         `json:"moreRowsBelong,omitempty"`
		Apart         bool         `json:"notConnected,omitempty"`
		Columns       []columnData `json:"columns"`
	}
	columnData struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		Action   string `json:"action"`
		Readable bool   `json:"readable"`
		Reason   string `json:"reason"`
	}
	problemData struct {
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Error string `json:"error,omitempty"`
	}
)

func (r *report) data() reportData {
	d := reportData{From: r.from, Rules: r.rules, Tables: []tableData{}}
	for n, t := range r.plan.Database.Tables {
		one := tableData{Name: t.String(), Rows: t.Rows}
		if r.result != nil {
			made := r.result.Tables[n]
			one.Rows, one.Hidden, one.NothingToHide = int64(made.Rows), made.Hidden, made.Same
			one.More, one.Apart = made.More, made.Apart
		}
		for i, c := range t.Columns {
			v := r.plan.Verdicts[t][i]
			action := string(v.Action)
			if v.Action == mask.Undecided {
				action = "undecided"
			}
			readable := v.Action == mask.Keep || v.Action == mask.Listed || v.Action == mask.Short
			one.Columns = append(one.Columns, columnData{Name: c.Name, Type: c.Type, Action: action, Readable: readable, Reason: v.Reason})
		}
		d.Tables = append(d.Tables, one)
	}
	if r.result == nil {
		return d
	}
	d.To, d.Seconds = r.to, r.took.Round(time.Millisecond).Seconds()
	for _, one := range r.start {
		d.Only = append(d.Only, onlyData{Column: one.Column, Rows: len(one.Rows)})
	}
	for _, p := range r.result.Problems {
		d.Problems = append(d.Problems, problemData{Kind: p.Step.Kind, Name: p.Step.Name, Error: p.Err.Error()})
	}
	for _, s := range r.result.LeftOut {
		d.LeftOut = append(d.LeftOut, problemData{Kind: s.Kind, Name: s.Name})
	}
	return d
}

// number writes 1234567 as 1,234,567.
func number[N int | int64](n N) string {
	s := strconv.FormatInt(int64(n), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return number(n) + " " + thing + "s"
}

func estimate(rows int64) string {
	if rows == 0 {
		return ""
	}
	return "about " + number(rows) + " rows"
}
