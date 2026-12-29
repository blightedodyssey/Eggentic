package maker

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
)

// PinnedTool is a tool as the person approved it.
type PinnedTool struct {
	Name string `json:"name"`
	Sum  string `json:"sum"`
}

// gate stands between an agent and a server. The agent sees the tools of the
// grant and no others, and only as long as they are what the person saw. What a
// server adds or changes later never gets through, so a grant can't grow.
type gate struct {
	grant Grant
	up    server
	still func() error // Says why the grant no longer counts. Optional.
}

// list is what the server offers now of what was approved.
func (g *gate) list() ([]Tool, error) {
	if err := g.counts(); err != nil {
		return nil, err
	}
	all, err := g.up.Tools()
	if err != nil {
		return nil, err
	}
	var out []Tool
	for _, t := range all {
		if slices.Contains(g.grant.Tools, PinnedTool{Name: t.Name, Sum: t.Sum()}) {
			out = append(out, t)
		}
	}
	return out, nil
}

// call passes a call on. The server's list is read before each one, because a
// tool can become another one at any time.
func (g *gate) call(name string, args json.RawMessage) (json.RawMessage, error) {
	if !slices.ContainsFunc(g.grant.Tools, func(p PinnedTool) bool { return p.Name == name }) {
		return nil, fmt.Errorf("%s was not approved for this connection", oneLine(name, 60))
	}
	now, err := g.list()
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(now, func(t Tool) bool { return t.Name == name }) {
		return nil, fmt.Errorf("%s is not what it was when it was approved. The person can look at it again under Make", oneLine(name, 60))
	}
	return g.up.Call(name, args)
}

func (g *gate) counts() error {
	if g.still == nil {
		return nil
	}
	return g.still()
}

// Serve is the MCP server that agents start for a published connection or API
// action. It reads requests line by line until the agent hangs up.
func (s *Store) Serve(kind Kind, name string, in io.Reader, out io.Writer) error {
	v, err := s.current(kind, name)
	if err != nil {
		return err
	}
	g := &gate{grant: v.Grant, still: func() error {
		if now, err := s.current(kind, name); err != nil || now.N != v.N {
			return fmt.Errorf("%s was changed or taken back under Make. Start the agent again", name)
		}
		return nil
	}}
	if g.up, err = s.connect(v); err != nil {
		return err
	}
	defer g.up.Close()
	return g.serve(name, in, out)
}

// connect starts what a version stands for, if it is still what was approved.
func (s *Store) connect(v Version) (server, error) {
	if v.Draft.Kind == KindAPI {
		return newAPIServer(v.Draft, remoteTransport, os.Getenv), nil
	}
	m := v.Draft.MCP
	if m.URL != "" {
		return greet(newRemote(m.URL, remoteTransport), callTimeout)
	}
	if p := changed(v.Grant.Pins); p != "" {
		return nil, fmt.Errorf("%s is not what it was when it was approved, so it was not started. Look at it again under Make", p)
	}
	real, err := resolve(m.Program)
	if err != nil {
		return nil, err
	}
	if len(v.Grant.Pins) == 0 || real != v.Grant.Pins[0].Path {
		return nil, errors.New("the program is another one than was approved, so it was not started. Look at it again under Make")
	}
	// Not in the agent's folder, where an agent could put a file that the
	// program picks up.
	dir := filepath.Join(s.dir, "servers", v.Draft.Name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	cmd := exec.Command(real, m.Args...)
	cmd.Dir = dir
	cmd.Env = passed(m.Pass, os.LookupEnv)
	cmd.Stderr = os.Stderr
	p, err := startPipe(cmd)
	if err != nil {
		return nil, err
	}
	return greet(p, callTimeout)
}

// passed is what a server gets to see of the variables: the usual ones, and
// those the person named.
func passed(names []string, lookup func(string) (string, bool)) []string {
	var out []string
	for _, n := range append([]string{"PATH", "HOME", "USER", "LANG", "TERM", "TMPDIR", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"}, names...) {
		if v, ok := lookup(n); ok {
			out = append(out, n+"="+v)
		}
	}
	return out
}

// serve answers an agent. It knows only what a list of tools needs.
func (g *gate) serve(name string, in io.Reader, out io.Writer) error {
	r := bufio.NewReaderSize(in, 64<<10)
	var writing sync.Mutex
	var calls sync.WaitGroup
	defer calls.Wait()
	reply := func(m message) {
		m.JSONRPC = "2.0"
		b, err := json.Marshal(m)
		if err != nil {
			return
		}
		writing.Lock()
		defer writing.Unlock()
		_, _ = out.Write(append(b, '\n'))
	}
	busy := make(chan struct{}, 8)
	for {
		line, err := readLine(r, maxAnswer)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var m message
		if json.Unmarshal(line, &m) != nil || m.Method == "" || len(m.ID) == 0 {
			continue // A notification, or nothing at all.
		}
		busy <- struct{}{}
		calls.Add(1)
		go func() {
			defer func() { <-busy; calls.Done() }()
			res, e := g.answer(name, m)
			reply(message{ID: m.ID, Result: res, Error: e})
		}()
	}
}

func (g *gate) answer(name string, m message) (json.RawMessage, *rpcError) {
	ok := func(v any) (json.RawMessage, *rpcError) {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, &rpcError{-32603, err.Error()}
		}
		return b, nil
	}
	switch m.Method {
	case "initialize":
		return ok(map[string]any{
			"protocolVersion": mcpVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]string{"name": name, "version": "1"},
		})
	case "ping":
		return ok(struct{}{})
	case "tools/list":
		list, err := g.list()
		if err != nil {
			return nil, &rpcError{-32603, err.Error()}
		}
		if list == nil {
			list = []Tool{}
		}
		return ok(map[string]any{"tools": list})
	case "tools/call":
		var p struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil, &rpcError{-32602, "the call can't be read"}
		}
		res, err := g.call(p.Name, p.Args)
		if err != nil { // The agent reads this one, unlike an error of the protocol.
			return ok(map[string]any{"isError": true, "content": []any{map[string]string{"type": "text", "text": err.Error()}}})
		}
		return res, nil
	}
	return nil, &rpcError{-32601, "not offered here"}
}

// readLine reads one line of at most limit bytes, without its end.
func readLine(r *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		if line = append(line, part...); len(line) > limit {
			return nil, fmt.Errorf("a line is longer than %d bytes", limit)
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF) && len(line) > 0:
			return line, nil
		case err != nil:
			return nil, err
		default:
			return line[:len(line)-1], nil
		}
	}
}
