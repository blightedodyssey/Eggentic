package live

import (
	"context"
	"testing"
)

type says string

func (s says) Run(context.Context, string, ...string) ([]byte, error) { return []byte(s), nil }

// Older versions of Hyprland tell no stable ID, and it is not promised to be text.
func TestListWindowsStableID(t *testing.T) {
	for in, want := range map[string]string{``: "", `,"stableId":"1800004a"`: "1800004a", `,"stableId":74`: "74"} {
		all, err := NewHyprland(says(`[{"address":"0xa1","class":"notes"`+in+`}]`), 0).ListWindows()
		if err != nil || len(all) != 1 || all[0].StableID != want || all[0].AppID != "notes" {
			t.Errorf("%s: %+v, %v", in, all, err)
		}
	}
}
