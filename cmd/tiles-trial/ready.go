package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
)

// ready refuses before any window opens, when the trial can't work here or
// would get in the way of the person's own windows.
func ready(elsewhere int) error {
	if _, err := exec.LookPath("alacritty"); err != nil {
		return fmt.Errorf("the trial's windows are Alacritty's: %w", err)
	}
	type client struct {
		Address   string   `json:"address"`
		Grouped   []string `json:"grouped"`
		Workspace struct {
			ID int `json:"id"`
		} `json:"workspace"`
	}
	var here client
	var all []client
	if err := errors.Join(hyprctl(&here, "activewindow", "-j"), hyprctl(&all, "clients", "-j")); err != nil {
		return err
	}
	for _, c := range all {
		if c.Workspace.ID == elsewhere {
			return fmt.Errorf("there are windows on workspace %d: name an empty one with -workspace", elsewhere)
		}
		// A new window joins the group that has the keyboard, and the trial
		// makes its windows float.
		if here.Address != "" && c.Workspace.ID == here.Workspace.ID && len(c.Grouped) > 0 {
			return errors.New("some windows on this workspace are in a group, and the trial's would join it: start it on another workspace")
		}
	}
	return nil
}

func hyprctl(into any, args ...string) error {
	out, err := exec.Command("hyprctl", args...).Output()
	if err == nil {
		err = json.Unmarshal(out, into)
	}
	if err != nil {
		return fmt.Errorf("hyprctl %s: %w", args[0], err)
	}
	return nil
}
