package maker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
)

const maxOpenAPI = 4 << 20

// Operation is one entry of an OpenAPI description to choose from.
type Operation struct {
	ID    string `json:"id"` // Such as "GET /repos/{owner}".
	About string `json:"about"`
}

type openAPI struct {
	OpenAPI string `json:"openapi"`
	Servers []struct {
		URL string `json:"url"`
	} `json:"servers"`
	Paths map[string]map[string]json.RawMessage `json:"paths"`

	whole any
}

type apiOperation struct {
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Parameters  []any  `json:"parameters"`
	RequestBody any    `json:"requestBody"`
}

// readOpenAPI reads a description from a JSON file on this computer. Nothing is
// fetched for it, also not what it refers to elsewhere.
func readOpenAPI(path string) (*openAPI, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("give the full path of the file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("%s can't be read", path)
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a plain file", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxOpenAPI+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxOpenAPI {
		return nil, fmt.Errorf("the description is longer than %d MB", maxOpenAPI>>20)
	}
	var d openAPI
	if json.Unmarshal(b, &d) != nil || json.Unmarshal(b, &d.whole) != nil {
		return nil, errors.New("this is not an OpenAPI description in JSON. One in YAML has to be turned into JSON first")
	}
	if !strings.HasPrefix(d.OpenAPI, "3.") {
		return nil, errors.New("only OpenAPI 3 can be read")
	}
	return &d, nil
}

// Operations lists what a description offers.
func Operations(path string) ([]Operation, error) {
	d, err := readOpenAPI(path)
	if err != nil {
		return nil, err
	}
	var out []Operation
	for at, all := range d.Paths {
		for method, raw := range all {
			var op apiOperation
			if !slices.Contains(methods, strings.ToUpper(method)) || json.Unmarshal(raw, &op) != nil {
				continue
			}
			out = append(out, Operation{ID: strings.ToUpper(method) + " " + at, About: oneLine(op.Summary, 120)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) == 0 {
		return nil, errors.New("the description holds no operation")
	}
	return out, nil
}

// FromOpenAPI fills in an API action from one operation of a description. The
// person still sees and checks all of it.
func FromOpenAPI(path, id string) (Draft, error) {
	d, err := readOpenAPI(path)
	if err != nil {
		return Draft{}, err
	}
	method, at, _ := strings.Cut(id, " ")
	raw, ok := d.Paths[at][strings.ToLower(method)]
	if !ok {
		return Draft{}, fmt.Errorf("there is no operation %s", oneLine(id, 120))
	}
	var op apiOperation
	if err := json.Unmarshal(raw, &op); err != nil {
		return Draft{}, errors.New("the operation can't be read")
	}
	a := &API{Method: method, Path: at}
	if len(d.Servers) > 0 {
		u, err := checkAddress(d.Servers[0].URL)
		if err != nil {
			return Draft{}, fmt.Errorf("the description names no usable host: %w", err)
		}
		a.Origin, a.Path = "https://"+u.Host, strings.TrimSuffix(u.Path, "/")+at
	}
	shared := []any{}
	if p, ok := d.Paths[at]["parameters"]; ok {
		if err := json.Unmarshal(p, &shared); err != nil {
			return Draft{}, errors.New("the operation's parameters can't be read")
		}
	}
	for _, p := range append(shared, op.Parameters...) {
		in, use, err := d.parameter(p)
		if err != nil {
			return Draft{}, err
		}
		if i := slices.IndexFunc(a.Inputs, func(o Input) bool { return o.Name == in.Name }); i >= 0 {
			a.Inputs[i] = in // The operation's own one counts.
		} else if use {
			a.Inputs = append(a.Inputs, in)
		}
	}
	if op.RequestBody != nil {
		more, err := d.body(op.RequestBody)
		if err != nil {
			return Draft{}, err
		}
		a.Inputs = append(a.Inputs, more...)
	}
	about := op.Summary
	if about == "" {
		about = op.Description
	}
	return Draft{Kind: KindAPI, About: oneLine(about, 300), API: a}, nil
}

// follow resolves references within the description. One that leads elsewhere is
// refused: it could change after the person looked.
func (d *openAPI) follow(v any, depth int) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("a part of the description can't be read")
	}
	ref, ok := m["$ref"].(string)
	if !ok {
		return m, nil
	}
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("the description refers to %s. Only what is in the file itself can be used", oneLine(ref, 100))
	}
	if depth > 10 {
		return nil, errors.New("the description refers to itself")
	}
	at := d.whole
	for _, name := range strings.Split(ref[2:], "/") {
		name = strings.NewReplacer("~1", "/", "~0", "~").Replace(name)
		m, ok := at.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s is not in the description", oneLine(ref, 100))
		}
		at = m[name]
	}
	return d.follow(at, depth+1)
}

func (d *openAPI) parameter(v any) (in Input, use bool, err error) {
	m, err := d.follow(v, 0)
	if err != nil {
		return in, false, err
	}
	in.Name, _ = m["name"].(string)
	in.In, _ = m["in"].(string)
	in.Required, _ = m["required"].(bool)
	kind, err := d.simple(m["schema"])
	if err != nil {
		return in, false, err
	}
	in.Type = kind
	if in.In != "path" && in.In != "query" || kind == "" {
		if in.Required {
			return in, false, fmt.Errorf("the operation needs %s in a form that can't be filled in here", oneLine(in.Name, 60))
		}
		return in, false, nil
	}
	return in, true, nil
}

// simple is the type of a schema, or "" if it isn't a simple one.
func (d *openAPI) simple(v any) (string, error) {
	if v == nil {
		return "string", nil
	}
	m, err := d.follow(v, 0)
	if err != nil {
		return "", err
	}
	if t, _ := m["type"].(string); t == "string" || t == "integer" || t == "boolean" {
		return t, nil
	}
	return "", nil
}

func (d *openAPI) body(v any) ([]Input, error) {
	m, err := d.follow(v, 0)
	if err != nil {
		return nil, err
	}
	content, _ := m["content"].(map[string]any)
	media, ok := content["application/json"].(map[string]any)
	if !ok {
		return nil, errors.New("the operation wants something else than JSON in its body")
	}
	schema, err := d.follow(media["schema"], 0)
	if err != nil {
		return nil, err
	}
	props, _ := schema["properties"].(map[string]any)
	needed, _ := schema["required"].([]any)
	var out []Input
	for name, p := range props {
		kind, err := d.simple(p)
		if err != nil {
			return nil, err
		}
		in := Input{Name: name, In: "body", Type: kind, Required: slices.Contains(needed, any(name))}
		if kind != "" {
			out = append(out, in)
		} else if in.Required {
			return nil, fmt.Errorf("the operation needs %s in a form that can't be filled in here", oneLine(name, 60))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
