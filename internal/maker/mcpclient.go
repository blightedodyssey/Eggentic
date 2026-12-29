package maker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	mcpVersion   = "2025-06-18"
	maxAnswer    = 1 << 20 // One message of a server.
	maxTools     = 200
	lookTimeout  = 20 * time.Second
	grace        = time.Second // For a server to end by itself.
	callTimeout  = 2 * time.Minute
	maxToolPages = 10
)

// server is an MCP server as the gate and the look at it use it: it can list
// its tools and call one. Whatever else a server offers or asks for is left
// out, because the person never saw it.
type server interface {
	Tools() ([]Tool, error)
	Call(name string, args json.RawMessage) (json.RawMessage, error)
	Close() error
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// sender sends one request and returns its result. With notify there is none.
type sender interface {
	send(ctx context.Context, method string, params any, notify bool) (json.RawMessage, error)
	Close() error
}

// client speaks MCP over a sender.
type client struct {
	sender
	timeout time.Duration
}

// greet does the handshake.
func greet(s sender, timeout time.Duration) (*client, error) {
	c := &client{sender: s, timeout: timeout}
	_, err := c.ask("initialize", map[string]any{
		"protocolVersion": mcpVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "borderline-make", "version": "1"},
	})
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		_, err = s.send(ctx, "notifications/initialized", nil, true)
	}
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	return c, nil
}

func (c *client) ask(method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	return c.send(ctx, method, params, false)
}

func (c *client) Tools() ([]Tool, error) {
	var out []Tool
	cursor := ""
	for page := 0; page < maxToolPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := c.ask("tools/list", params)
		if err != nil {
			return nil, err
		}
		var got struct {
			Tools []Tool `json:"tools"`
			Next  string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			return nil, fmt.Errorf("the server's list of tools can't be read: %w", err)
		}
		for i, t := range got.Tools {
			got.Tools[i].InputSchema = plainJSON(t.InputSchema)
		}
		if out = append(out, got.Tools...); len(out) > maxTools {
			return nil, fmt.Errorf("the server offers more than %d tools", maxTools)
		}
		if cursor = got.Next; cursor == "" {
			break
		}
	}
	names := map[string]bool{}
	for _, t := range out {
		if t.Name == "" || names[t.Name] {
			return nil, errors.New("the server offers two tools with one name, or one without")
		}
		names[t.Name] = true
	}
	return out, nil
}

// plainJSON writes a value anew. A key that comes twice would otherwise reach an
// agent in full, while everything here only looks at the last one.
func plainJSON(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if len(raw) == 0 || dec.Decode(&v) != nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func (c *client) Call(name string, args json.RawMessage) (json.RawMessage, error) {
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	return c.ask("tools/call", map[string]any{"name": name, "arguments": args})
}

// pipe is a server that runs here and speaks over its input and output.
type pipe struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    sync.Mutex // Held while a message is written.
	mu     sync.Mutex // For the two below.
	next   int
	wait   map[string]chan message
	dead   chan struct{}
	reason error
	once   sync.Once
}

func startPipe(cmd *exec.Cmd) (*pipe, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	// A group of its own, so that what it starts ends with it.
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL // It also ends if this program is killed.
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &pipe{cmd: cmd, in: in, wait: map[string]chan message{}, dead: make(chan struct{})}
	go p.read(out)
	return p, nil
}

func (p *pipe) read(out io.Reader) {
	r := bufio.NewReaderSize(out, 64<<10)
	var line []byte
	var err error
	for {
		var part []byte
		part, err = r.ReadSlice('\n')
		if line = append(line, part...); len(line) > maxAnswer {
			err = errors.New("the server's answer is too long")
			break
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			break
		}
		p.take(line)
		line = nil
	}
	if errors.Is(err, io.EOF) {
		err = errors.New("the server ended")
	}
	p.reason = err
	close(p.dead)
}

// take gives an answer to whoever waits for it. A request of the server itself
// is refused, and what it only mentions is dropped.
func (p *pipe) take(line []byte) {
	var m message
	if json.Unmarshal(line, &m) != nil {
		return // Some servers write their log here.
	}
	if m.Method != "" {
		if len(m.ID) > 0 {
			_ = p.write(message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{-32601, "not offered here"}})
		}
		return
	}
	p.mu.Lock()
	ch := p.wait[string(m.ID)]
	delete(p.wait, string(m.ID))
	p.mu.Unlock()
	if ch != nil {
		ch <- m
	}
}

func (p *pipe) write(m message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	p.out.Lock()
	defer p.out.Unlock()
	_, err = p.in.Write(append(b, '\n'))
	return err
}

func (p *pipe) send(ctx context.Context, method string, params any, notify bool) (json.RawMessage, error) {
	m := message{JSONRPC: "2.0", Method: method}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		m.Params = b
	}
	if notify {
		return nil, p.write(m)
	}
	ch := make(chan message, 1)
	p.mu.Lock()
	p.next++
	m.ID = json.RawMessage(fmt.Sprint(p.next))
	p.wait[string(m.ID)] = ch
	p.mu.Unlock()
	sent := make(chan error, 1)
	go func() { sent <- p.write(m) }() // A server that doesn't read must not hold this up.
	for {
		select {
		case err := <-sent:
			if err != nil {
				return nil, fmt.Errorf("the server takes nothing more: %w", err)
			}
			sent = nil
		case a := <-ch:
			return result(a)
		case <-p.dead:
			return nil, p.reason
		case <-ctx.Done():
			return nil, errors.New("the server doesn't answer")
		}
	}
}

func result(m message) (json.RawMessage, error) {
	if m.Error != nil {
		return nil, fmt.Errorf("the server says: %s", oneLine(m.Error.Message, 200))
	}
	if len(m.Result) == 0 || string(m.Result) == "null" {
		return nil, errors.New("the server gives an empty answer")
	}
	return m.Result, nil
}

func (p *pipe) Close() error {
	p.once.Do(func() {
		_ = p.in.Close()
		select {
		case <-p.dead: // It may still run, with its output closed or too long.
		case <-time.After(grace):
		}
		p.kill()
		_ = p.cmd.Wait()
	})
	return nil
}

// kill ends the server and everything that it started.
func (p *pipe) kill() { _ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL) }

// remote is a server with an address (MCP's "streamable HTTP").
type remote struct {
	url     string
	http    *http.Client
	until   time.Time // The end of everything, if it is set.
	session string
	next    int
	mu      sync.Mutex
}

// newRemote never follows a redirect: another address is another server.
func newRemote(url string, rt http.RoundTripper) *remote {
	return &remote{url: url, http: &http.Client{
		Transport:     rt,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (r *remote) send(ctx context.Context, method string, params any, notify bool) (json.RawMessage, error) {
	if !r.until.IsZero() {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, r.until)
		defer stop()
	}
	r.mu.Lock()
	r.next++
	id, session := fmt.Sprint(r.next), r.session
	r.mu.Unlock()
	body := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		body["params"] = params
	}
	if !notify {
		body["id"] = json.RawMessage(id)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("User-Agent", "borderline-make")
	if method != "initialize" {
		req.Header.Set("Mcp-Protocol-Version", mcpVersion)
	}
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	res, err := r.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the server can't be reached: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, errNeedsKey
	case res.StatusCode >= 300 && res.StatusCode < 400:
		return nil, errors.New("the server sends to another address, which you didn't name")
	case res.StatusCode >= 400:
		return nil, fmt.Errorf("the server answers with the error %d", res.StatusCode)
	}
	if s := res.Header.Get("Mcp-Session-Id"); s != "" {
		r.mu.Lock()
		r.session = s
		r.mu.Unlock()
	}
	if notify {
		return nil, nil
	}
	return r.answer(res, id)
}

var errNeedsKey = errors.New("the server wants a key or a sign-in, and Make never gives one. Add it by hand with the brief")

// answer finds the message with this id, alone or in a stream of events.
func (r *remote) answer(res *http.Response, id string) (json.RawMessage, error) {
	in := io.LimitReader(res.Body, maxAnswer+1)
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		b, err := io.ReadAll(in)
		if err != nil {
			return nil, err
		}
		if len(b) > maxAnswer {
			return nil, errors.New("the server's answer is too long")
		}
		var m message
		if json.Unmarshal(b, &m) != nil || string(m.ID) != id {
			return nil, errors.New("the server doesn't answer as an MCP server")
		}
		return result(m)
	}
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, maxAnswer+1)
	var data strings.Builder
	for lines.Scan() {
		line := lines.Text()
		if part, ok := strings.CutPrefix(line, "data:"); ok {
			data.WriteString(strings.TrimPrefix(part, " "))
			continue
		}
		if line != "" {
			continue
		}
		var m message
		if json.Unmarshal([]byte(data.String()), &m) == nil && m.Method == "" && string(m.ID) == id {
			return result(m)
		}
		data.Reset()
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("the server ended before it answered")
}

func (r *remote) Close() error { return nil }
