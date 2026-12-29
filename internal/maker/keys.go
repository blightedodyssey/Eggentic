package maker

import (
	"encoding/json"
	"maps"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Everything here catches the usual ways to write a key where it doesn't
// belong. It can't catch all of them.

// The rules that Border-line has for the words of a server's command, taken
// over from its internal/mcp. Every program here can see the arguments of the
// others, so they are strict. Border-line also refuses its whole list for one
// name that looks like a key to them.
var (
	// secret names a key, perhaps does so only if the value looks like one, and
	// harmless never does.
	secret   = regexp.MustCompile(`(?i)((token|secret|password|passwd|passphrase|pwd|credentials?|authorization|(api|access|auth|private)keys?)|(^|[_.-])(pass|jwt|cookie|bearer|pat)|[_.-]keys?)([_.-]?[0-9]+|[_.-]base)?$`)
	perhaps  = regexp.MustCompile(`(?i)^(x-)?(key|auth)$`)
	harmless = regexp.MustCompile(`(?i)^(no|ask|min|max)[_.-]|(cache|foreign|partition|primary|public|row|sort)[_.-]?keys?$`)
	// noKey is a value that is none, whatever its name says.
	noKey = regexp.MustCompile(`(?i)^(|true|false|yes|no|on|off|none|null|env:\w+|.+\.(crt|env|json|key|pem|toml|txt|ya?ml))$`)
	// known is how the keys of well-known services begin.
	known = regexp.MustCompile(`(^|[^A-Za-z0-9])(gh[opsur]_[A-Za-z0-9]{20}|github_pat_|glpat-|xox[abeprs]-|xapp-[0-9]|(AKIA|ASIA)[A-Z0-9]{16}|AIza[A-Za-z0-9_-]{30}|(hf|npm|ntn|lin_api|[rs]k_(live|test))_[A-Za-z0-9]{20}|tvly-[A-Za-z0-9-]{20}|eyJ[A-Za-z0-9_-]{10,}\.|-----BEGIN|Bearer +[^$ ])|(^|[^A-Za-z0-9-])sk-([A-Za-z_-]*[0-9]){3}[A-Za-z0-9_-]{4}`)

	pair    = regexp.MustCompile(`(?:^|[\s"'{,;&|(])([A-Za-z0-9_.-]+)["']?(?:=|:\s*)["']?([^\s"',;&|)}]+)`)
	carrier = regexp.MustCompile(`(?i)^--?(e|env|h|headers?)=`)
	address = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]+`)
	long    = regexp.MustCompile(`[A-Za-z0-9+]{16,}`)
)

// The rules for texts, where a person may well write about keys. They ask for
// more of the key itself.
var (
	wrote = regexp.MustCompile(`(^|[^A-Za-z0-9])(gh[opsur]_[A-Za-z0-9]{16}|github_pat_[A-Za-z0-9_]{16}|glpat-[A-Za-z0-9_-]{16}|xox[abeprs]-[A-Za-z0-9-]{10}|xapp-[0-9]-[A-Za-z0-9-]{8}|(AKIA|ASIA)[A-Z0-9]{16}|AIza[A-Za-z0-9_-]{30}|(hf|npm|ntn|lin_api|[rs]k_(live|test))_[A-Za-z0-9]{16}|tvly-[A-Za-z0-9-]{20}|eyJ[A-Za-z0-9_-]{10,}\.|-----BEGIN [A-Z ]*PRIVATE KEY|sk-([A-Za-z_-]*[0-9]){3}[A-Za-z0-9_-]{4}|sk-[A-Za-z0-9]{20})`)
	// bearer is what comes before a key in a header.
	bearer = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])bearer +([A-Za-z0-9._~+/-]{12,})`)
	// A name that stands for a key, with a value behind it.
	namedKey = regexp.MustCompile(`(?i)([a-z0-9_-]*?)(token|secret|passwd|password|passphrase|credential|api[ _-]?key|access[_-]?key|private[_-]?key|authorization)["']?\s*[=:]\s*["']?([^\s"',;]{8,})`)
	// The mark of a page in a long list is called a token too.
	pageMark = regexp.MustCompile(`(?i)(page|next|continuation|cursor|sync|csrf)[_-]?$`)
	// A name and password before the @ of an address.
	userInfo = regexp.MustCompile(`://[^/\s@]*:[^/\s@]+@`)
	varOK    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// looksLikeKey reports whether a text holds what looks like a key.
func looksLikeKey(s string) bool {
	if wrote.MatchString(s) || userInfo.MatchString(s) {
		return true
	}
	for _, m := range bearer.FindAllStringSubmatch(s, -1) {
		if strings.ContainsAny(m[1], "0123456789") {
			return true
		}
	}
	for _, m := range namedKey.FindAllStringSubmatch(s, -1) {
		value := m[3]
		switch {
		case strings.EqualFold(m[2], "token") && pageMark.MatchString(m[1]), noKey.MatchString(value), isPath(value):
		case strings.HasPrefix(value, "$"), address.MatchString(value): // The name of a variable, a page about keys.
		case strings.ContainsAny(value, "0123456789") && strings.IndexFunc(value, unicode.IsLetter) >= 0:
			return true
		}
	}
	return false
}

// keyInWords is the name under which the words of a command hold a key, or "":
// --api-key VALUE, --token=VALUE, API_KEY=VALUE or X-Api-Key: VALUE. One word
// can hold others, as for sh -c. With prompts, a word can also be a sentence,
// where a person may well write about keys. So a value has to look like one
// there, or stand behind the name of a variable as in PASS=VALUE.
func keyInWords(words []string, prompts bool) string {
	for i, w := range words {
		w = carrier.ReplaceAllString(w, "")
		if strings.HasPrefix(w, "-") && i+1 < len(words) && !strings.HasPrefix(words[i+1], "-") && given(w, words[i+1]) {
			return w
		}
		parts := strings.Fields(w)
		told := prompts && isSentence(parts)
		given := func(name, value string) bool {
			assigned := name == strings.ToUpper(name) && strings.Contains(w, name+"=")
			return given(name, value) && (!told || assigned || random(value, false))
		}
		for _, m := range pair.FindAllStringSubmatch(w, -1) {
			if given(m[1], m[2]) {
				return m[1]
			}
		}
		if !told && known.MatchString(w) || userInfo.MatchString(w) {
			return oneLine(w, 8)
		}
		for _, a := range address.FindAllString(w, -1) {
			u, err := url.Parse(a)
			if err != nil {
				continue
			}
			for k, all := range u.Query() {
				if slices.ContainsFunc(all, func(v string) bool { return given(k, v) }) {
					return k
				}
			}
		}
		if len(parts) > 1 && !told {
			if name := keyInWords(parts, prompts); name != "" {
				return name
			}
		}
	}
	return ""
}

// isSentence reports whether words are written for a reader, and are neither a
// command with options nor a header.
func isSentence(words []string) bool {
	return len(words) > 2 && !strings.ContainsAny(words[0], ":=") &&
		!slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, "-") })
}

// given reports whether a value with this name looks like a key.
func given(name, value string) bool {
	name = strings.TrimLeft(name, "-")
	switch {
	case harmless.MatchString(name), noKey.MatchString(value), isPath(value):
		return false
	case secret.MatchString(name):
		return true
	}
	return perhaps.MatchString(name) && random(strings.NewReplacer("-", "", "_", "").Replace(value), false)
}

// isPath reports whether a value is a file's place, where a key may well be. A
// key can begin with a slash too.
func isPath(v string) bool {
	return (filepath.IsAbs(v) || strings.HasPrefix(v, "~/")) && !random(v, true)
}

// random reports whether no person would write such a text: it is long, and
// mixes letters with digits, or even small ones, capitals and digits.
func random(v string, capitals bool) bool {
	return slices.ContainsFunc(long.FindAllString(v, -1), func(s string) bool {
		digits, small, big := count(s)
		return digits > 1 && small+big > 1 && (!capitals || small > 1 && big > 1)
	})
}

func count(s string) (digits, small, big int) {
	for _, r := range s {
		switch {
		case unicode.IsDigit(r):
			digits++
		case unicode.IsLower(r):
			small++
		case unicode.IsUpper(r):
			big++
		}
	}
	return digits, small, big
}

// isVariable reports whether a text can be the name of a variable, and doesn't
// look like the key itself. Some keys are made of the same characters. Names
// are mostly capitals and may end with a year.
func isVariable(s string) bool {
	digits, small, _ := count(s)
	key := known.MatchString(s) || random(s, false) && (small > 0 || digits*4 > len(s))
	return varOK.MatchString(s) && !key
}

// keyIn names the part of a draft that holds what looks like a key, or "".
func (d Draft) keyIn() string {
	var names []string
	switch {
	case d.MCP != nil:
		// What the server says is not what the person typed.
		m := *d.MCP
		m.Offer = nil
		d.MCP = &m
		names = m.Pass
		if keyInWords(m.Args, false) != "" {
			return "args"
		}
		if keyInWords([]string{m.URL}, false) != "" {
			return "url"
		}
	case d.CLI != nil:
		if keyInWords(d.CLI.Args, true) != "" {
			return "args"
		}
	case d.API != nil:
		names = []string{d.API.Key}
		for _, in := range d.API.Inputs {
			if looksLikeKey(in.Name+"="+in.Sample) || perhaps.MatchString(in.Name) && given(in.Name, in.Sample) {
				return "sample"
			}
		}
		if keyInWords([]string{d.API.Origin + d.API.Path}, false) != "" {
			return "path"
		}
	}
	for _, n := range names {
		// A typo is a finding. What could be the key itself is not even saved.
		if n != "" && !isVariable(n) && (random(n, false) || known.MatchString(n)) {
			return "key"
		}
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
			for _, one := range v {
				if at := look(name, one); at != "" {
					return at
				}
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
