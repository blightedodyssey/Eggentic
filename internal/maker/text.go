package maker

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// hiddenIn names the first character of a text that can't be seen, or "". Such
// characters could tell an agent something that the person never saw.
func hiddenIn(s string, lines bool) string {
	all := []rune(s)
	at := func(i int) rune {
		if i < 0 || i >= len(all) {
			return 0
		}
		return all[i]
	}
	for i, r := range all {
		last := at(i - 1)
		switch {
		case r == 0x200D && (unicode.IsSymbol(last) || last == 0xFE0F) && unicode.IsSymbol(at(i+1)): // Joins two signs into one.
		case r == 0xFE0F && (unicode.IsSymbol(last) || unicode.IsPunct(last) || unicode.IsDigit(last)): // Makes a sign colorful.
		case lines && (r == '\n' || r == '\t' || r == '\r' && at(i+1) == '\n'):
		case r == unicode.ReplacementChar, unicode.IsControl(r), unicode.Is(unicode.Cf, r),
			unicode.Is(unicode.Co, r), r == '\u2028', r == '\u2029', r == '\u2800',
			unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r), unicode.Is(unicode.Variation_Selector, r):
			return fmt.Sprintf("U+%04X", r)
		}
	}
	return ""
}

var (
	// How the keys of well-known services begin.
	knownKey = regexp.MustCompile(`(^|[^A-Za-z0-9])(gh[opsur]_[A-Za-z0-9]{16}|github_pat_|glpat-|xox[abeprs]-|(AKIA|ASIA)[A-Z0-9]{16}|AIza[A-Za-z0-9_-]{30}|(hf|npm|[rs]k_(live|test))_[A-Za-z0-9]{16}|eyJ[A-Za-z0-9_-]{10,}\.|-----BEGIN|(?i:bearer) +[A-Za-z0-9._~+/-]{12}|sk-[A-Za-z0-9_-]{16})`)
	// A name that stands for a key, with a value behind it.
	namedKey = regexp.MustCompile(`(?i)(token|secret|passwd|password|passphrase|credential|api[_-]?key|access[_-]?key|private[_-]?key|authorization)["']?\s*[=:]\s*["']?([^\s"',;]{6,})`)
	// What Border-line takes for a key in its list. One entry like that, and it
	// refuses the whole list.
	appKey = regexp.MustCompile(`(^|[^A-Za-z0-9])(xapp-[0-9]|(ntn|lin_api)_[A-Za-z0-9]{20}|tvly-[A-Za-z0-9-]{20})|(^|[^A-Za-z0-9-])sk-([A-Za-z_-]*[0-9]){3}[A-Za-z0-9_-]{4}`)
	// An option or a line that names a key, with nothing behind it.
	keyOption = regexp.MustCompile(`(?i)^--?[a-z0-9_-]*(token|secret|passwd|password|passphrase|credential|api[_-]?key|access[_-]?key|private[_-]?key|authorization)$`)
	// A name and password before the @ of an address.
	userInfo = regexp.MustCompile(`://[^/\s@]*:[^/\s@]+@`)
	varOK    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// looksLikeKey catches the usual ways to write a key where it doesn't belong.
// It can't catch all of them.
func looksLikeKey(s string) bool {
	if knownKey.MatchString(s) || appKey.MatchString(s) || userInfo.MatchString(s) {
		return true
	}
	for _, m := range namedKey.FindAllStringSubmatch(s, -1) {
		if strings.ContainsAny(m[2], "0123456789") && strings.IndexFunc(m[2], unicode.IsLetter) >= 0 {
			return true
		}
	}
	return false
}

// keyIn names the part of a draft that holds what looks like a key, or "".
func (d Draft) keyIn() string {
	if d.MCP != nil { // What the server says is not what the person typed.
		m := *d.MCP
		m.Offer = nil
		d.MCP = &m
	}
	b, err := json.Marshal(d)
	var all any
	if err != nil || json.Unmarshal(b, &all) != nil {
		return ""
	}
	var look func(name string, v any) string
	look = func(name string, v any) string {
		switch v := v.(type) {
		case string:
			if looksLikeKey(v) {
				return name
			}
		case []any:
			last := ""
			for _, one := range v {
				if at := look(name, one); at != "" {
					return at
				}
				s, _ := one.(string)
				if keyOption.MatchString(last) && looksLikeKey(last+"="+s) {
					return name
				}
				last = s
			}
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(v)) {
				if s, ok := v[k].(string); ok && looksLikeKey(k+"="+s) { // A row of a view.
					return k
				}
				if at := look(k, v[k]); at != "" {
					return at
				}
			}
		}
		return ""
	}
	return look("", all)
}

// words are the letters and digits of a text, in small letters. Two texts that
// a person would say the same way have the same words.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// says reports whether all words of a phrase come in a text, one after another.
func says(text, phrase string) bool {
	t, p := " "+strings.Join(words(text), " ")+" ", strings.Join(words(phrase), " ")
	return p != "" && strings.Contains(t, " "+p+" ")
}

// oneLine is a text from elsewhere, such as a server's name for a tool, made
// fit to be shown in a line.
func oneLine(s string, limit int) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			r = ' '
		}
		if h := hiddenIn(string(r), false); h != "" {
			b.WriteString("[" + h + "]")
			continue
		}
		b.WriteRune(r)
	}
	out := []rune(strings.Join(strings.Fields(b.String()), " "))
	if len(out) > limit {
		return string(out[:limit-1]) + "…"
	}
	return string(out)
}
