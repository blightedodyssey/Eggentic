package maker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// API is one request to one fixed place, with named blanks to fill in.
type API struct {
	Method string  `json:"method"`
	Origin string  `json:"origin"` // https://host, and nothing behind it.
	Path   string  `json:"path"`   // Such as /repos/{owner}/issues.
	Inputs []Input `json:"inputs"`
	// Key is the name of the variable with the key, and Header where it goes.
	Key    string `json:"key"`
	Header string `json:"header"`
	// Keep are the parts of the answer that the agent gets to see, such as
	// items[].title. Everything else is dropped here.
	Keep     []string `json:"keep"`
	MaxBytes int      `json:"max_bytes"`
	Seconds  int      `json:"seconds"`
	// Example is a made-up answer to try Keep with.
	Example string `json:"example"`
}

// Input is a blank in the request.
type Input struct {
	Name     string `json:"name"`
	In       string `json:"in"`   // path, query or body
	Type     string `json:"type"` // string, integer or boolean
	Required bool   `json:"required"`
	Sample   string `json:"sample"`
}

const (
	defaultBytes, maxBytes     = 256 << 10, maxAnswer
	defaultSeconds, maxSeconds = 15, 60
	maxInput                   = 4000
)

var (
	methods  = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}
	inputOK  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,59}$`)
	blank    = regexp.MustCompile(`\{([^{}]*)\}`)
	pathOK   = regexp.MustCompile(`^/[A-Za-z0-9._~!$&'()*+,;=:@%/{}-]*$`)
	headerOK = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,59}$`)
	keepOK   = regexp.MustCompile(`^[^.\[\]\s]+(\[\])?(\.[^.\[\]\s]+(\[\])?)*$`)
	// Headers that would change where a request goes or how it is read.
	ownHeaders = []string{"host", "content-length", "transfer-encoding", "connection", "content-type", "cookie", "accept"}
)

func (a *API) limits() (size int, wait time.Duration) {
	size, seconds := a.MaxBytes, a.Seconds
	if size == 0 {
		size = defaultBytes
	}
	if seconds == 0 {
		seconds = defaultSeconds
	}
	return size, time.Duration(seconds) * time.Second
}

func (d Draft) checkAPI() []Finding {
	var f findings
	a := d.API
	d.shared(&f)
	if d.About == "" {
		f.stop("about", "Say in a sentence what the action is for. The agents choose by it.")
	}
	if !slices.Contains(methods, a.Method) {
		f.stop("method", "The method is one of %s.", strings.Join(methods, ", "))
	} else if a.Method != "GET" {
		f.note("method", "%s can change something at %s. Not every agent asks before it uses a tool. Pi never does.", a.Method, hostOf(a.Origin))
	}
	if u, err := checkAddress(a.Origin); err != nil {
		f.stop("origin", "%s.", upper(err.Error()))
	} else if u.Path != "" && u.Path != "/" {
		f.stop("origin", "Only https:// and the host go here. The rest belongs into the path.")
	}
	if ip := net.ParseIP(strings.Trim(hostName(a.Origin), "[]")); hostName(a.Origin) == "localhost" || ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		f.note("origin", "This is an address on this computer or in your own network.")
	}
	f.text("path", a.Path, 500, false)
	if !pathOK.MatchString(a.Path) || strings.Contains(a.Path, "//") || slices.Contains(strings.Split(a.Path, "/"), "..") {
		f.stop("path", "The path begins with / and holds no spaces, no ? and no .. .")
	}
	a.checkInputs(&f)
	if a.Key != "" && !varOK.MatchString(a.Key) || looksLikeKey(a.Key) {
		f.stop("key", "This can't be the name of a variable. Its value never goes here.")
	}
	if (a.Key == "") != (a.Header == "") {
		f.stop("key", "Name both the variable with the key and the header it goes into, or neither.")
	}
	if a.Header != "" && (!headerOK.MatchString(a.Header) || slices.Contains(ownHeaders, strings.ToLower(a.Header))) {
		f.stop("header", "%q can't carry a key.", oneLine(a.Header, 40))
	}
	if len(clean(a.Keep)) == 0 {
		f.stop("keep", "Name at least one part of the answer that the agent may see.")
	}
	for _, k := range clean(a.Keep) {
		if f.text("keep", k, 200, false); !keepOK.MatchString(k) {
			f.stop("keep", "%q is not a part of an answer. Write it like items[].title.", oneLine(k, 60))
		}
	}
	if a.MaxBytes < 0 || a.MaxBytes > maxBytes {
		f.stop("max_bytes", "The limit for an answer is at most %d bytes.", maxBytes)
	}
	if a.Seconds < 0 || a.Seconds > maxSeconds {
		f.stop("seconds", "The time limit is at most %d seconds.", maxSeconds)
	}
	f.text("example", a.Example, 20000, true)
	if a.Example == "" {
		f.stop("example", "Give a made-up answer, so that the parts can be tried.")
	} else if !json.Valid([]byte(a.Example)) {
		f.stop("example", "The made-up answer is not valid JSON.")
	}
	return f
}

func (a *API) checkInputs(f *findings) {
	seen := map[string]bool{}
	for _, in := range a.Inputs {
		switch {
		case !inputOK.MatchString(in.Name):
			f.stop("inputs", "%q can't be the name of an input.", oneLine(in.Name, 60))
		case seen[in.Name]:
			f.stop("inputs", "There are two inputs called %s.", in.Name)
		case !slices.Contains([]string{"path", "query", "body"}, in.In):
			f.stop("inputs", "%s goes into the path, the query or the body.", in.Name)
		case !slices.Contains([]string{"string", "integer", "boolean"}, in.Type):
			f.stop("inputs", "%s is a string, an integer or a boolean.", in.Name)
		case in.In == "body" && a.Method == "GET":
			f.stop("inputs", "%s can't go into the body, because GET has none.", in.Name)
		case (in.In == "path") != strings.Contains(a.Path, "{"+in.Name+"}"):
			f.stop("inputs", "Write {%s} into the path exactly if the input goes there.", in.Name)
		case in.In == "path" && !in.Required:
			f.stop("inputs", "%s is part of the path, so it is always needed.", in.Name)
		}
		seen[in.Name] = true
		if f.text("inputs", in.Sample, 500, false); in.Sample == "" {
			f.stop("inputs", "Give a made-up value for %s.", oneLine(in.Name, 60))
		} else if _, err := in.value(typed(in.Type, in.Sample)); err != nil {
			f.stop("inputs", "The made-up value: %s.", err)
		}
	}
	for _, m := range blank.FindAllStringSubmatch(a.Path, -1) {
		if !seen[m[1]] {
			f.stop("path", "There is no input for {%s}.", oneLine(m[1], 60))
		}
	}
	if len(a.Inputs) > 20 {
		f.stop("inputs", "20 inputs are the limit.")
	}
}

// typed turns what the person typed as a made-up value into what an agent would
// send.
func typed(kind, s string) any {
	switch kind {
	case "integer":
		if _, err := strconv.ParseInt(s, 10, 64); err == nil {
			return json.Number(s)
		}
	case "boolean":
		if s == "true" || s == "false" {
			return s == "true"
		}
	}
	return s
}

// value checks what an agent sent for an input, and returns it as text.
func (in Input) value(v any) (string, error) {
	switch v := v.(type) {
	case string:
		if in.Type == "string" {
			if len(v) > maxInput {
				return "", fmt.Errorf("%s is longer than %d characters", in.Name, maxInput)
			}
			// Some servers undo the encoding before they look for the way up.
			if in.In == "path" && (v == "" || v == "." || strings.Contains(v, "..") || strings.ContainsAny(v, `/\%`)) {
				return "", fmt.Errorf("%s is one part of the path, so it holds no / and no .. .", in.Name)
			}
			return v, nil
		}
	case json.Number:
		if _, err := strconv.ParseInt(string(v), 10, 64); err == nil && in.Type == "integer" {
			return string(v), nil
		}
	case bool:
		if in.Type == "boolean" {
			return strconv.FormatBool(v), nil
		}
	}
	return "", fmt.Errorf("%s has to be a %s", in.Name, in.Type)
}

// request fills in the blanks. Everything an agent sent is encoded, so it can't
// change where the request goes.
func (a *API) request(ctx context.Context, raw json.RawMessage) (*http.Request, error) {
	args := map[string]any{}
	if len(raw) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&args); err != nil {
			return nil, errors.New("the inputs can't be read")
		}
	}
	path, query, body := a.Path, url.Values{}, map[string]any{}
	for _, in := range a.Inputs {
		v, given := args[in.Name]
		delete(args, in.Name)
		if !given || v == nil {
			if in.Required {
				return nil, fmt.Errorf("%s is missing", in.Name)
			}
			continue
		}
		s, err := in.value(v)
		if err != nil {
			return nil, err
		}
		switch in.In {
		case "path":
			path = strings.ReplaceAll(path, "{"+in.Name+"}", url.PathEscape(s))
		case "query":
			query.Set(in.Name, s)
		case "body":
			body[in.Name] = v
		}
	}
	for name := range args {
		return nil, fmt.Errorf("there is no input %s", oneLine(name, 60))
	}
	var in io.Reader
	if len(body) > 0 {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		in = bytes.NewReader(b)
	}
	to := strings.TrimSuffix(a.Origin, "/") + path
	if len(query) > 0 {
		to += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, a.Method, to, in)
	if err != nil {
		return nil, err
	}
	home, err := url.Parse(a.Origin)
	if err != nil || origin(req.URL) != origin(home) {
		return nil, errors.New("this would go to another address")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "borderline-make")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}
