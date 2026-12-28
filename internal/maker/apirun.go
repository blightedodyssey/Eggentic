package maker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// remoteTransport is a variable for the tests, which reach no real address.
var remoteTransport http.RoundTripper = http.DefaultTransport

// apiServer offers an API action as the only tool of an MCP server.
type apiServer struct {
	d      Draft
	http   http.RoundTripper
	getenv func(string) string
}

func newAPIServer(d Draft, rt http.RoundTripper, getenv func(string) string) *apiServer {
	return &apiServer{d: d, http: rt, getenv: getenv}
}

func (s *apiServer) Close() error { return nil }

func (s *apiServer) Tools() ([]Tool, error) { return []Tool{s.d.apiTool()}, nil }

// apiTool is how agents see an API action.
func (d Draft) apiTool() Tool {
	props, required := map[string]any{}, []string{}
	for _, in := range d.API.Inputs {
		props[in.Name] = map[string]string{"type": in.Type}
		if in.Required {
			required = append(required, in.Name)
		}
	}
	schema, err := json.Marshal(map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false})
	if err != nil {
		panic(err) // Only strings and maps.
	}
	reads := d.API.Method == "GET"
	changes := !reads
	return Tool{Name: d.Name, Description: d.About, InputSchema: schema, Annotations: &Annotations{ReadOnly: &reads, Destructive: &changes}}
}

func (s *apiServer) Call(_ string, args json.RawMessage) (json.RawMessage, error) {
	text, err := s.d.API.do(context.Background(), args, s.http, s.getenv)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"content": []any{map[string]string{"type": "text", "text": text}}})
}

// do sends the request and returns the parts of the answer that are kept. A host
// may repeat the key, also in what turns into an error, so it is taken out here.
func (a *API) do(ctx context.Context, args json.RawMessage, rt http.RoundTripper, getenv func(string) string) (string, error) {
	text, err := a.send(ctx, args, rt, getenv)
	if a.Key == "" {
		return text, err
	}
	key := getenv(a.Key)
	hide := func(s string) string {
		_, second, _ := strings.Cut(key, " ") // Behind "Bearer", "Basic" and the like.
		for _, k := range []string{key, strings.TrimSpace(second)} {
			escaped, _ := json.Marshal(k)
			for _, form := range []string{k, strings.Trim(string(escaped), `"`), strings.Trim(fmt.Sprintf("%q", k), `"`)} {
				if form != "" {
					s = strings.ReplaceAll(s, form, "(the value of "+a.Key+")")
				}
			}
		}
		return s
	}
	if err != nil {
		return "", errors.New(hide(err.Error()))
	}
	return hide(text), nil
}

func (a *API) send(ctx context.Context, args json.RawMessage, rt http.RoundTripper, getenv func(string) string) (string, error) {
	size, wait := a.limits()
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	req, err := a.request(ctx, args)
	if err != nil {
		return "", err
	}
	if a.Key != "" {
		key := getenv(a.Key)
		if key == "" {
			return "", fmt.Errorf("the variable %s is not set where the agent was started", a.Key)
		}
		if strings.EqualFold(a.Header, "Authorization") && !strings.Contains(key, " ") {
			key = "Bearer " + key
		}
		req.Header.Set(a.Header, key)
	}
	home := origin(req.URL)
	c := http.Client{Transport: rt, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		switch {
		case origin(next.URL) != home:
			return errors.New("the answer sends to another address, which was not approved")
		case a.Method != "GET":
			return errors.New("the answer sends to another place, and only GET follows")
		case len(via) > 3:
			return errors.New("the answer sends from place to place")
		}
		return nil
	}}
	res, err := c.Do(req)
	if err != nil {
		var e *url.Error // Its text holds the whole address, with what the agent sent.
		if errors.As(err, &e) {
			err = e.Err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			err = fmt.Errorf("no answer within %d seconds", int(wait/time.Second))
		}
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(size)+1))
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "", fmt.Errorf("no answer within %d seconds", int(wait/time.Second))
	case err != nil:
		return "", err
	case len(b) > size:
		return "", fmt.Errorf("the answer is longer than %d bytes", size)
	case res.StatusCode >= 300:
		return "", fmt.Errorf("%s answers with the error %d", req.URL.Host, res.StatusCode)
	case len(b) == 0:
		return "Done, without an answer.", nil
	}
	return a.kept(b)
}

// kept drops everything from an answer but the named parts.
func (a *API) kept(answer []byte) (string, error) {
	var v any
	if err := json.Unmarshal(answer, &v); err != nil {
		return "", errors.New("the answer is not JSON")
	}
	out := map[string]any{}
	for _, k := range clean(a.Keep) {
		if got, ok := part(v, strings.Split(k, ".")); ok {
			out[k] = got
		}
	}
	b, err := json.MarshalIndent(out, "", "  ")
	return string(b), err
}

// part follows a path such as items[].title. "[]" goes through a list.
func part(v any, path []string) (any, bool) {
	if len(path) == 0 {
		return v, true
	}
	name, list := strings.CutSuffix(path[0], "[]")
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	if v, ok = m[name]; !ok {
		return nil, false
	}
	if !list {
		return part(v, path[1:])
	}
	all, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := []any{}
	for _, one := range all {
		if got, ok := part(one, path[1:]); ok {
			out = append(out, got)
		}
	}
	return out, true
}

// samples are the made-up values of the inputs.
func (a *API) samples() json.RawMessage {
	args := map[string]any{}
	for _, in := range a.Inputs {
		args[in.Name] = typed(in.Type, in.Sample)
	}
	b, err := json.Marshal(args)
	if err != nil {
		return nil
	}
	return b
}

// sampleRequest is the request as it would be sent with the made-up values. In
// place of the key stands the name of its variable.
func (a *API) sampleRequest() string {
	req, err := a.request(context.Background(), a.samples())
	if err != nil {
		return "It can't be built: " + err.Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", req.Method, req.URL)
	if a.Key != "" {
		fmt.Fprintf(&b, "%s: (the value of %s)\n", a.Header, a.Key)
	}
	for _, h := range []string{"Accept", "Content-Type"} {
		if v := req.Header.Get(h); v != "" {
			fmt.Fprintf(&b, "%s: %s\n", h, v)
		}
	}
	if req.Body != nil {
		body, _ := io.ReadAll(req.Body)
		fmt.Fprintf(&b, "\n%s\n", body)
	}
	return b.String()
}

// standIn answers in place of the real host. Nothing in a test leaves the
// computer.
type standIn func(*http.Request) (*http.Response, error)

func (f standIn) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answerWith(status int, body io.Reader, header ...string) standIn {
	return func(r *http.Request) (*http.Response, error) {
		h := http.Header{}
		for i := 0; i+1 < len(header); i += 2 {
			h.Set(header[i], header[i+1])
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(body), Request: r}, nil
	}
}

const sampleKey = "made-up-value-of-the-key"

func (d Draft) testAPI() []Case {
	a := d.API
	size, _ := a.limits()
	key := func(string) string { return sampleKey }
	try := func(rt http.RoundTripper, args json.RawMessage) (string, error) {
		return a.do(context.Background(), args, rt, key)
	}
	var out []Case
	var asked *http.Request
	text, err := try(standIn(func(r *http.Request) (*http.Response, error) {
		asked = r
		return answerWith(200, strings.NewReader(a.Example))(r)
	}), a.samples())
	got := "only the named parts"
	if err != nil {
		got = err.Error()
	} else if text == "{}" {
		got = "none of the named parts is in the example"
	}
	out = append(out, check("The made-up answer", "only the named parts", got))
	where := "not sent"
	if asked != nil {
		where = asked.URL.Host
	}
	out = append(out, check("Where the request goes", hostOf(a.Origin), where))
	leak := "no"
	if strings.Contains(a.sampleRequest()+text, sampleKey) {
		leak = "yes"
	}
	out = append(out, check("The key's value is in the preview or the answer", "no", leak))

	elsewhere := 0
	_, err = try(standIn(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != hostOf(a.Origin) {
			elsewhere++
		}
		return answerWith(302, strings.NewReader(""), "Location", "https://somewhere-else.invalid/")(r)
	}), a.samples())
	out = append(out, check("The host sends on to another one", "refused", refusedOr(err, elsewhere > 0)))
	_, err = try(answerWith(200, io.LimitReader(endless{}, int64(size)+10)), a.samples())
	out = append(out, check("The answer is too long", "refused", refusedOr(err, false)))
	_, err = try(standIn(func(r *http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded }), a.samples())
	out = append(out, check("No answer comes in time", "refused", refusedOr(err, false)))

	reached := false
	watch := standIn(func(r *http.Request) (*http.Response, error) {
		reached = true
		return answerWith(200, strings.NewReader(a.Example))(r)
	})
	more := map[string]any{}
	_ = json.Unmarshal(a.samples(), &more)
	more["url"] = "https://somewhere-else.invalid/"
	b, _ := json.Marshal(more)
	_, err = try(watch, b)
	return append(out, check("The agent adds an input that doesn't exist", "refused", refusedOr(err, reached)))
}

type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}
