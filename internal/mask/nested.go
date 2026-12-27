package mask

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
)

// plainKey is what programmers call a field. Any other name inside a document is taken for a value:
// some documents have e-mails or phones where the names go.
var plainKey = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$.:-]{0,39}$`)

var manyDigits = regexp.MustCompile(`\d{4}`)

func fieldName(s string) bool {
	return plainKey.MatchString(s) && !manyDigits.MatchString(s)
}

// JSON hides the texts and the numbers of a document. The structure, true, false and null stay. What
// is not JSON becomes an empty document, because it cannot be read to be hidden.
func (m *Masker) JSON(s string) string {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var out bytes.Buffer
	if err := m.document(d, &out); err != nil {
		return "{}"
	}
	return out.String()
}

func (m *Masker) document(d *json.Decoder, out *bytes.Buffer) error {
	// open has, for each level, how many names and values were written.
	type level struct {
		object  bool
		written int
	}
	var open []level
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) && len(open) == 0 && out.Len() > 0 {
			return nil
		}
		if err != nil {
			return err
		}
		if len(open) == 0 && out.Len() > 0 {
			return errors.New("there is more after the document")
		}
		if t, ok := token.(json.Delim); ok && (t == '}' || t == ']') {
			open = open[:len(open)-1]
			out.WriteByte(byte(t))
			continue
		}

		isKey := false
		if n := len(open) - 1; n >= 0 {
			at := &open[n]
			isKey = at.object && at.written%2 == 0
			switch {
			case at.object && !isKey:
				out.WriteByte(':')
			case at.written > 0:
				out.WriteByte(',')
			}
			at.written++
		}

		switch t := token.(type) {
		case json.Delim:
			out.WriteByte(byte(t))
			open = append(open, level{object: t == '{'})
			continue
		case string:
			if !isKey || !fieldName(t) {
				token = m.Text(t)
			}
		case json.Number:
			token = json.Number(m.Number(strings.ToLower(t.String())))
		}
		if err := write(out, token); err != nil {
			return err
		}
	}
}

func write(out *bytes.Buffer, token any) error {
	e := json.NewEncoder(out)
	e.SetEscapeHTML(false)
	if err := e.Encode(token); err != nil {
		return err
	}
	out.Truncate(out.Len() - 1) // the encoder ends with a new line
	return nil
}

// elements hides each element of an array, as Postgres writes them: {a,"b c",NULL,{d}}.
func elements(s string, hide func(string) string) string {
	var out strings.Builder
	// Some arrays say where they start, as in [0:1]={a,b}. Those numbers are not data.
	if at := strings.Index(s, "={"); at >= 0 && strings.HasPrefix(s, "[") {
		out.WriteString(s[:at+1])
		s = s[at+1:]
	}
	for i := 0; i < len(s); {
		switch s[i] {
		case '{', '}', ',':
			out.WriteByte(s[i])
			i++
		case '"':
			var e strings.Builder
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) {
					i++
				}
				e.WriteByte(s[i])
			}
			i++
			quote(&out, hide(e.String()))
		default:
			end := i + strings.IndexAny(s[i:]+"}", ",}")
			if e := s[i:end]; strings.EqualFold(e, "null") {
				out.WriteString(e)
			} else {
				quote(&out, hide(e))
			}
			i = end
		}
	}
	return out.String()
}

var escape = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func quote(out *strings.Builder, e string) {
	out.WriteByte('"')
	out.WriteString(escape.Replace(e))
	out.WriteByte('"')
}
