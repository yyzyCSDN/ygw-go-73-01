package cap

import "testing"

func TestCapacityLifecycle(t *testing.T) {
	m := NewManager()
	if err := m.RegisterRack("R01", 6); err != nil {
		t.Fatal(err)
	}
	if err := m.Reserve("R01", 4); err != nil {
		t.Fatal(err)
	}
	if err := m.Reserve("R01", 3); err == nil {
		t.Fatal("over capacity reserve should fail")
	}
	if err := m.Release("R01", 2); err != nil {
		t.Fatal(err)
	}
	used, capacity, err := m.Usage("R01")
	if err != nil || used != 2 || capacity != 6 {
		t.Fatalf("usage = %v/%v err = %v", used, capacity, err)
	}
	if err := m.ApplyCapacityChange("R01", 10); err != nil {
		t.Fatal(err)
	}
	if got := m.CapacityFor("R01"); got != 10 {
		t.Fatalf("capacity = %v", got)
	}
	if m.Generation() != 1 {
		t.Fatalf("generation = %d", m.Generation())
	}
	racks := m.Racks()
	if len(racks) != 1 || racks[0].ID != "R01" {
		t.Fatalf("racks = %+v", racks)
	}
}

// TestExpansionLetsNewDeviceFit reproduces the reported incident: a rack is
// expanded from 6kW to 10kW, after which a new device must be judged against
// the new capacity rather than the stale pre-expansion value.
func TestExpansionLetsNewDeviceFit(t *testing.T) {
	m := NewManager()
	if err := m.RegisterRack("R01", 6); err != nil {
		t.Fatal(err)
	}
	// Fill the rack up to its original 6kW ceiling.
	if err := m.Reserve("R01", 6); err != nil {
		t.Fatal(err)
	}
	// Before expansion, an additional 1kW device must be rejected.
	if err := m.Reserve("R01", 1); err == nil {
		t.Fatal("reserve above old capacity should fail")
	}
	// Expand the rack to 10kW.
	if err := m.ApplyCapacityChange("R01", 10); err != nil {
		t.Fatal(err)
	}
	// The capacity view must reflect the expansion immediately.
	if got := m.CapacityFor("R01"); got != 10 {
		t.Fatalf("capacity after expansion = %v", got)
	}
	// A new 4kW device now fits under the expanded capacity (4 used free
	// room of 4kW). Before the fix, Reserve read the stale snapshot (6)
	// and rejected this as over capacity.
	if err := m.Reserve("R01", 4); err != nil {
		t.Fatalf("reserve after expansion failed: %v", err)
	}
}

func TestPlanHelpers(t *testing.T) {
	if !CanFit(10, 4, 6) || CanFit(10, 4, 7) {
		t.Fatal("CanFit wrong")
	}
	if Remaining(10, 4) != 6 || Remaining(4, 10) != 0 {
		t.Fatal("Remaining wrong")
	}
	if !Overload(4, 10) || Overload(10, 4) {
		t.Fatal("Overload wrong")
	}
	m := NewManager()
	_ = m.RegisterRack("R02", 8)
	plan, err := BuildPlan(m, "R02", 9)
	if err != nil || plan.Approved {
		t.Fatalf("plan = %+v err = %v", plan, err)
	}
	plan, err = BuildPlan(m, "R02", 2)
	if err != nil || !plan.Approved {
		t.Fatalf("plan = %+v err = %v", plan, err)
	}
}
