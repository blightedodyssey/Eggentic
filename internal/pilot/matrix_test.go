package pilot

import "testing"

func TestP1TwentyCaseMatrix(t *testing.T) {
	rep := RunP1Matrix()
	if rep.Total != 20 {
		t.Fatalf("expected 20 P1 matrix cases, got %d", rep.Total)
	}
	byCat := make(map[Category]int)
	for _, c := range rep.Cases {
		byCat[c.Category]++
		if !c.Pass {
			t.Errorf("%s (%s) FAILED: %s", c.ID, c.Name, c.Failure)
		}
		if c.SideEffects.Launches != 0 || c.SideEffects.Approvals != 0 || c.SideEffects.Submits != 0 {
			t.Errorf("%s produced forbidden side effects: %+v", c.ID, c.SideEffects)
		}
	}
	for _, cat := range []Category{CatNormalAndBack, CatDuplicateNames, CatStaleAndReused, CatDetachedReconn} {
		if byCat[cat] != 5 {
			t.Errorf("category %s has %d cases, expected even split of 5", cat, byCat[cat])
		}
	}
	if !rep.FocusSafe {
		t.Fatalf("expected FocusSafe=true when all 20 cases pass")
	}
}
