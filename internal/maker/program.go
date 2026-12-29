package maker

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// approvedDirs are the folders a program may come from: what the system's
// package manager installs, and where the person's own tools go. An agent that
// works in a project can't be handed a program from that project this way.
//
// It is a variable for the tests.
var approvedDirs = func() []string {
	dirs := []string{"/usr/bin", "/usr/local/bin", "/usr/lib", "/opt"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".local", "share", "mise", "installs"))
	}
	return dirs
}

// Pin is one file as it was when the person said yes.
type Pin struct {
	Path string `json:"path"`
	Sum  string `json:"sum"`
}

// starters run something else that they are told, or fetch it first. What would
// be pinned is the starter and not the program.
var starters = map[string]string{
	"sh": "runs any text as a command", "bash": "runs any text as a command", "zsh": "runs any text as a command",
	"fish": "runs any text as a command", "dash": "runs any text as a command", "nu": "runs any text as a command",
	"env": "only starts another program", "sudo": "runs with more rights", "doas": "runs with more rights", "pkexec": "runs with more rights",
	"xargs": "only starts another program", "nohup": "only starts another program", "timeout": "only starts another program",
	"setsid": "only starts another program", "nice": "only starts another program", "stdbuf": "only starts another program",
	"systemd-run": "only starts another program", "bwrap": "only starts another program", "ssh": "runs commands elsewhere",
	"npx": "downloads programs", "bunx": "downloads programs", "pnpx": "downloads programs", "uvx": "downloads programs",
	"pipx": "downloads programs", "uv": "downloads programs", "npm": "downloads programs", "pnpm": "downloads programs",
	"yarn": "downloads programs", "bun": "downloads programs", "deno": "downloads programs", "mise": "downloads programs",
	"docker": "downloads programs", "podman": "downloads programs", "go": "downloads programs", "cargo": "downloads programs",
	"curl": "downloads what it is told", "wget": "downloads what it is told", "make": "runs what a project says",
	"awk": "runs any text as a command", "gawk": "runs any text as a command", "mawk": "runs any text as a command",
	"nawk": "runs any text as a command", "tclsh": "runs any text as a command", "expect": "runs any text as a command",
	"busybox": "only starts another program", "eval": "runs any text as a command",
}

// interpreters run a file that they are given. Before it, only these options are
// taken, because others make them run a text or load a file that nobody named.
var interpreters = map[string]struct{ name, alone, value *regexp.Regexp }{
	"python": {regexp.MustCompile(`^(python|pypy)[0-9.]*t?$`), regexp.MustCompile(`^-([bBdEIOPqRsSuvx]+|X(dev|utf8|faulthandler|importtime)|W[A-Za-z:]+)$`), regexp.MustCompile(`^-(X (dev|utf8|faulthandler|importtime)|W [A-Za-z:]+)$`)},
	"node":   {regexp.MustCompile(`^node(js)?[0-9.-]*$`), regexp.MustCompile(`^--(no-|trace-|enable-|expose-gc|use-|preserve-symlinks|experimental-strip-types|(max-old-space-size|stack-size|title|dns-result-order)=)[A-Za-z0-9-]*$`), nil},
	"ruby":   {regexp.MustCompile(`^ruby[0-9.]*$`), regexp.MustCompile(`^-[wv]$`), nil},
	"perl":   {regexp.MustCompile(`^perl[0-9.]*$`), regexp.MustCompile(`^-[wWtT]+$`), nil},
	"php":    {regexp.MustCompile(`^php[0-9.]*$`), regexp.MustCompile(`^-[nq]$`), nil},
	"lua":    {regexp.MustCompile(`^lua(jit)?[0-9.]*$`), nil, nil},
}

// changing are endings of files that a server writes to all the time. Pinned,
// they would stop it after its first change.
var changing = map[string]bool{".db": true, ".db3": true, ".sqlite": true, ".sqlite3": true, ".log": true, ".jsonl": true, ".csv": true}

// resolve finds a program in the approved folders and returns the file that
// really runs.
func resolve(name string) (string, error) {
	if name == "" {
		return "", errors.New("name a program")
	}
	if hiddenIn(name, false) != "" {
		return "", errors.New("the program's name holds a character that doesn't show")
	}
	base := filepath.Base(name)
	if why, ok := starters[base]; ok {
		return "", fmt.Errorf("%s %s. Name the program itself, already installed", base, why)
	}
	if !strings.Contains(name, "/") {
		at, err := find(name)
		if err != nil {
			return "", err
		}
		return resolve(at)
	}
	if !filepath.IsAbs(name) || filepath.Clean(name) != name {
		return "", errors.New("give the program's name or its full path")
	}
	real, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", fmt.Errorf("there is no program %s", name)
	}
	if err := runnable(real); err != nil {
		return "", err
	}
	if why, ok := starters[filepath.Base(real)]; ok && filepath.Base(real) != "busybox" {
		return "", fmt.Errorf("%s leads to %s, which %s", name, filepath.Base(real), why)
	}
	// Installers put the program elsewhere and a link into ~/.local/bin.
	if dirs := approvedDirs(); !within(name, dirs) && !within(real, dirs) {
		return "", fmt.Errorf("%s is not in a folder for installed programs", real)
	}
	if p := projectOf(real); p != "" {
		return "", fmt.Errorf("%s lies in the project %s, where an agent can change it. Install it first", real, p)
	}
	return real, nil
}

// find gives the path under which a program is installed. It may be a link that
// an update points elsewhere.
func find(name string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	dirs := approvedDirs()[:2]
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
	}
	for _, dir := range dirs {
		if at := filepath.Join(dir, name); runnable(at) == nil {
			return at, nil
		}
	}
	return "", fmt.Errorf("there is no program %s on this computer. Install it first", name)
}

// projectOf is the git project around a file, or "". The home folder doesn't
// count, because some keep their settings in git.
func projectOf(path string) string {
	home, _ := os.UserHomeDir()
	for dir := filepath.Dir(path); dir != home && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
	}
	return ""
}

// within reports whether a path lies in one of the folders, each taken as the
// place it really is.
func within(path string, dirs []string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		rel, err := filepath.Rel(dir, path)
		return err == nil && filepath.IsLocal(rel)
	})
}

// runnable says why a file can't be run, or shouldn't be.
func runnable(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("there is no program %s", path)
	}
	if !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not a program", path)
	}
	return othersWrite(path, fi)
}

// othersWrite refuses a file that somebody else could exchange.
func othersWrite(path string, fi os.FileInfo) error {
	if fi.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("everybody on this computer can change %s", path)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Uid != 0 && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s belongs to somebody else", path)
	}
	return nil
}

// checkArgs refuses arguments that make a program run a text, and finds the
// files among them that have to stay as they are.
func checkArgs(f *findings, program string, args []string) (files []string) {
	script := -1
	if base, ok := interpreter(program); ok {
		var why string
		if script, why = scriptOf(base, args); why != "" {
			f.stop("args", "%s", why)
		}
	}
	for i, a := range args {
		f.text("args", a, 500, false)
		path := a
		if name, value, ok := strings.Cut(a, "="); ok && strings.HasPrefix(name, "-") {
			path = value
		}
		if strings.Contains(path, "../") || strings.HasPrefix(path, "~") || strings.HasPrefix(path, "./") {
			f.stop("args", "Write the path %s out in full.", path)
			continue
		}
		fi, err := os.Stat(path)
		if !filepath.IsAbs(path) || err != nil || !fi.Mode().IsRegular() || i != script && changing[filepath.Ext(path)] {
			continue
		}
		if p := projectOf(path); p != "" {
			f.stop("args", "%s lies in the project %s, where an agent can change it. Install it first.", path, p)
		}
		files = append(files, path)
	}
	return files
}

func interpreter(program string) (string, bool) {
	for name, i := range interpreters {
		if i.name.MatchString(filepath.Base(program)) {
			return name, true
		}
	}
	return "", false
}

// scriptOf finds the file that an interpreter runs. What comes after it belongs
// to that file's program. It returns -1 and says why if something else runs.
func scriptOf(base string, args []string) (int, string) {
	i := interpreters[base]
	for n := 0; n < len(args); n++ {
		a := args[n]
		switch {
		case !strings.HasPrefix(a, "-"):
			return n, ""
		case i.alone != nil && i.alone.MatchString(a):
		case i.value != nil && n+1 < len(args) && i.value.MatchString(a+" "+args[n+1]):
			n++
		default:
			return -1, fmt.Sprintf("Before its file, %s takes no %s here. It could run a text or something that you didn't name.", base, oneLine(a, 40))
		}
	}
	return -1, ""
}

// needsFile refuses an interpreter that isn't told by a full path which file is
// the program. Only a file can be pinned.
func needsFile(f *findings, program string, args []string) {
	base, ok := interpreter(program)
	if !ok {
		return
	}
	if n, why := scriptOf(base, args); why == "" {
		if n >= 0 && filepath.IsAbs(args[n]) {
			if fi, err := os.Stat(args[n]); err == nil && fi.Mode().IsRegular() {
				return
			}
		}
		f.stop("args", "Give %s the full path of the file it should run, before everything else.", base)
	}
}

// pin remembers what is in a program and in the files it is given.
func pin(paths ...string) ([]Pin, error) {
	var out []Pin
	for _, p := range paths {
		s, err := sumFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, Pin{Path: p, Sum: s})
	}
	return out, nil
}

// changed names the first file that is not what it was, or "".
func changed(pins []Pin) string {
	for _, p := range pins {
		if now, err := sumFile(p.Path); err != nil || now != p.Sum {
			return p.Path
		}
	}
	return ""
}

func sumFile(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil {
		return "", err
	} else if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a plain file", path)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
