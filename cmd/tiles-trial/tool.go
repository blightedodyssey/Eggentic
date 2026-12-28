package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The stand-in plays the agents' own tools. It says how it is doing when the
// trial tells it to, in the way that terminals show in a tab (OSC 7501), and
// writes down everything that is typed into it. No real tool, account or model
// takes part.

// toolNames are the commands that the app starts for its two tiles.
var toolNames = []string{"claude", "agy"}

func toolSocket(home string, tile int) string {
	return filepath.Join(home, fmt.Sprintf("tool%d.sock", tile))
}

func toolLog(home string, tile int) string {
	return filepath.Join(home, fmt.Sprintf("tool%d.log", tile))
}

func standIn(name string, args []string) error {
	if slices.Contains(args, "--version") {
		fmt.Println("0.0.0 (stand-in)")
		return nil
	}
	if !terminal(1) { // The app asks something else about the tool.
		return nil
	}
	home, tile := os.Getenv("HOME"), slices.Index(toolNames, name)
	path := toolSocket(home, tile)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err // The one of an earlier start.
	}
	if _, err := raw(0); err != nil {
		return err
	}
	fmt.Printf("%s, a stand-in\r\n", name)
	log, err := os.OpenFile(toolLog(home, tile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	orders, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	go func() {
		for {
			c, err := orders.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			state, kind, _ := strings.Cut(strings.TrimSpace(line), " ")
			report := "state=" + state
			if kind != "" {
				report += ":kind=" + kind
			}
			fmt.Printf("\x1b]7501;%s\x1b\\%s %s\r\n", report, state, kind)
			_ = c.Close()
		}
	}()
	buf := make([]byte, 4096)
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return nil
		}
		if _, err := log.Write(buf[:n]); err != nil {
			return err
		}
	}
}
