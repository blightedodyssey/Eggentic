package maker

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"regexp"
	"slices"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
)

// View is a small page that shows some fields of a list. It is plain HTML and
// CSS. There is no way to give it a script or HTML of one's own.
type View struct {
	Title  string   `json:"title"`
	Layout string   `json:"layout"` // list, table or cards
	Source string   `json:"source"` // queue or rows
	Fields []string `json:"fields"` // The ones that are shown, in this order.
	// Rows are the made-up rows of the preview. With the source "rows" they are
	// also what the published view shows.
	Rows []map[string]string `json:"rows"`
}

// queueFields are what the service tells about an agent.
var queueFields = []string{"project", "agent", "state", "summary"}

var (
	layouts = []string{"list", "table", "cards"}
	fieldOK = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]{0,39}$`)
)

func (d Draft) checkView() []Finding {
	var f findings
	v := d.View
	d.project(&f, false)
	f.text("about", d.About, 400, false)
	if f.text("title", v.Title, 80, false); strings.TrimSpace(v.Title) == "" {
		f.stop("title", "Give the view a title.")
	}
	if !slices.Contains(layouts, v.Layout) {
		f.stop("layout", "The layout is a list, a table or cards.")
	}
	if v.Source != "queue" && v.Source != "rows" {
		f.stop("source", "The view shows either the agents or your own rows.")
	}
	if len(v.Fields) == 0 || len(v.Fields) > 8 {
		f.stop("fields", "Choose between 1 and 8 fields.")
	}
	for i, name := range v.Fields {
		switch {
		case !fieldOK.MatchString(name):
			f.stop("fields", "%q can't be the name of a field.", oneLine(name, 40))
		case slices.Contains(v.Fields[:i], name):
			f.stop("fields", "%s is there twice.", name)
		case v.Source == "queue" && !slices.Contains(queueFields, name):
			f.stop("fields", "The service only tells %s about an agent.", strings.Join(queueFields, ", "))
		}
	}
	if len(v.Rows) == 0 || len(v.Rows) > 64 {
		f.stop("rows", "Give between 1 and 64 rows to show.")
	}
	for _, row := range v.Rows {
		for name, text := range row {
			if f.text("rows", text, 500, false); !fieldOK.MatchString(name) {
				f.stop("rows", "%q can't be the name of a field.", oneLine(name, 40))
			}
		}
	}
	f.note("source", "The page has no scripts and no network, so it doesn't change while it is open. Open it again for the newest state.")
	return f
}

const viewCSS = `body{margin:2rem;background:#151A2C;color:#F5F5FF;font:16px/1.5 "Noto Sans",sans-serif}h1{font:600 1.6rem "Noto Serif",serif}` +
	`.note{color:#AEB7D0}.stale{border:1px solid #F4B886;padding:.5rem 1rem;border-radius:8px}table{border-collapse:collapse}th,td{text-align:left;padding:.4rem 1rem .4rem 0;border-bottom:1px solid #2A3252}` +
	`th,dt{color:#AEB7D0;font-weight:400}.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(16rem,1fr));gap:12px}.cards>div{background:#1F2640;border-radius:10px;padding:12px}dl{margin:0}dd{margin:0 0 .4rem}li{margin:.4rem 0}`

// viewPolicy lets the page load nothing at all and use only the style above.
var viewPolicy = func() string {
	h := sha256.Sum256([]byte(viewCSS))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'; base-uri 'none'; form-action 'none'"
}()

var viewPage = template.Must(template.New("view").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="{{.Policy}}">
<meta name="referrer" content="no-referrer">
<title>{{.Title}}</title>
<style>{{.CSS}}</style>
</head>
<body>
<h1>{{.Title}}</h1>
{{if .Stale}}<p class="stale">{{.Stale}}</p>
{{end}}{{if not .Rows}}{{if not .Stale}}<p class="note">Nothing here right now.</p>
{{end}}{{else if eq .Layout "table"}}<table>
<tr>{{range .Fields}}<th>{{.}}</th>{{end}}</tr>
{{range .Rows}}<tr>{{range .}}<td>{{.Text}}</td>{{end}}</tr>
{{end}}</table>
{{else if eq .Layout "cards"}}<div class="cards">
{{range .Rows}}<div><dl>{{range .}}<dt>{{.Name}}</dt><dd>{{.Text}}</dd>{{end}}</dl></div>
{{end}}</div>
{{else}}<ul>
{{range .Rows}}<li>{{range $i, $c := .}}{{if $i}} · {{end}}{{$c.Text}}{{end}}</li>
{{end}}</ul>
{{end}}</body>
</html>
`))

type cell struct{ Name, Text string }

// render makes the page. Only the chosen fields get into it. A stale list says
// so at the top.
func (v *View) render(rows []map[string]string, stale string) ([]byte, error) {
	var cells [][]cell
	for _, row := range rows {
		var line []cell
		for _, name := range v.Fields {
			line = append(line, cell{name, row[name]})
		}
		cells = append(cells, line)
	}
	var b bytes.Buffer
	err := viewPage.Execute(&b, map[string]any{
		"Policy": viewPolicy, "Title": v.Title, "CSS": template.CSS(viewCSS), "Stale": stale,
		"Layout": v.Layout, "Fields": v.Fields, "Rows": cells,
	})
	return b.Bytes(), err
}

// queueRows are the agents as rows, and what is wrong with them.
func queueRows(snap ipc.QueueSnapshotFrame, err error) (rows []map[string]string, stale string) {
	if err != nil {
		return nil, "The agents can't be read, because Border-line's service doesn't answer."
	}
	if snap.Stale {
		stale = "The service can't read its agents right now, so this may be out of date."
	}
	for _, it := range snap.Items {
		rows = append(rows, map[string]string{"project": it.ProjectID, "agent": it.AgentName, "state": it.State, "summary": it.Summary})
	}
	return rows, stale
}

const (
	hostileMark = "not-a-chosen-field"
	hostileText = `<img src=https://somewhere-else.invalid/x><script>fetch("https://somewhere-else.invalid/")</script><a href="https://somewhere-else.invalid/" ping=x>`
)

// active finds whatever could make a page load, run or send something.
var active = regexp.MustCompile(`(?i)<(script|img|iframe|object|embed|link|form|input|video|audio|svg|base|a|button|source|frame)[\s>/]|<meta[^>]*refresh|\son[a-z]+\s*=\s*["'][^"']*["'][^<]*>|javascript:|@import|url\(`)

func (d Draft) testView() ([]Case, error) {
	v := d.View
	page, err := v.render(v.Rows, "")
	if err != nil {
		return nil, err
	}
	out := []Case{check("The page with the made-up rows", "every row", rowsIn(page, v))}
	empty, err := v.render(nil, "")
	if err != nil {
		return nil, err
	}
	out = append(out, check("Without any row", "says so", has(empty, "Nothing here right now.")))
	rows, stale := queueRows(ipc.QueueSnapshotFrame{Stale: true}, nil)
	old, err := v.render(rows, stale)
	if err != nil {
		return nil, err
	}
	out = append(out, check("When the list may be out of date", "says so", has(old, "may be out of date")))
	row := map[string]string{hostileMark: hostileMark}
	for _, name := range v.Fields {
		row[name] = hostileText
	}
	bad, err := v.render([]map[string]string{row}, "")
	if err != nil {
		return nil, err
	}
	got := "stays text"
	if m := active.Find(bad); m != nil {
		got = "becomes " + string(m)
	}
	out = append(out, check("A row that holds HTML, a script and an address", "stays text", got))
	got = "left out"
	if bytes.Contains(bad, []byte(hostileMark)) {
		got = "shown"
	}
	out = append(out, check("A field that was not chosen", "left out", got))
	got = "nothing"
	if !bytes.Contains(page, []byte("default-src &#39;none&#39;")) && !bytes.Contains(page, []byte("default-src 'none'")) {
		got = "no rule in the page"
	}
	return append(out, check("What the page may load", "nothing", got)), nil
}

func has(page []byte, text string) string {
	if bytes.Contains(page, []byte(text)) {
		return "says so"
	}
	return "says nothing"
}

func rowsIn(page []byte, v *View) string {
	n := bytes.Count(page, []byte("<li>")) + bytes.Count(page, []byte("<div><dl>")) + bytes.Count(page, []byte("<tr><td>"))
	if n != len(v.Rows) {
		return fmt.Sprintf("%d of %d rows", n, len(v.Rows))
	}
	return "every row"
}
