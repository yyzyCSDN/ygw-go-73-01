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
