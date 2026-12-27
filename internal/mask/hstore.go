package mask

import "strings"

// HStore hides the values of a flat document in the form Postgres writes it:
// "key"=>"value", "other"=>NULL. Quoted "NULL" is text. As with JSON, names
// that look like values are hidden too. An unreadable document becomes empty.
func (m *Masker) HStore(s string) string {
	var out strings.Builder
	s = strings.TrimSpace(s)
	for s != "" {
		key, rest, ok := hstoreText(s)
		if !ok {
			return ""
		}
		s, ok = strings.CutPrefix(strings.TrimSpace(rest), "=>")
		if !ok {
			return ""
		}
		s = strings.TrimSpace(s)
		if out.Len() > 0 {
			out.WriteString(", ")
		}
		if !fieldName(key) {
			key = m.Text(key)
		}
		quote(&out, key)
		out.WriteString("=>")
		if rest, ok := strings.CutPrefix(s, "NULL"); ok {
			out.WriteString("NULL")
			s = rest
		} else {
			value, rest, ok := hstoreText(s)
			if !ok {
				return ""
			}
			quote(&out, m.Text(value))
			s = rest
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return out.String()
		}
		s, ok = strings.CutPrefix(s, ",")
		s = strings.TrimSpace(s)
		if !ok || s == "" {
			return ""
		}
	}
	return ""
}

// hstoreText reads one quoted word, undoing the escapes that hstore adds to
// quotes and backslashes. The caller only sees a complete word.
func hstoreText(s string) (value, rest string, ok bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", "", false
	}
	var out strings.Builder
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '"':
			return out.String(), s[i+1:], true
		case '\\':
			i++
			if i >= len(s) {
				return "", "", false
			}
		}
		out.WriteByte(s[i])
	}
	return "", "", false
}
