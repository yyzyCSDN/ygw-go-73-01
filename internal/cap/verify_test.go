package cap

import "testing"

func TestCapUsesLatestRack(t *testing.T) {
	m := NewManager()
	if err := m.RegisterRack("R01", 6); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyCapacityChange("R01", 10); err != nil {
		t.Fatal(err)
	}
	if got := m.CapacityFor("R01"); got != 10 {
		t.Fatalf("capacity = %v, want 10", got)
	}
	if err := m.Reserve("R01", 8); err != nil {
		t.Fatalf("8kW device must fit after expansion to 10kW: %v", err)
	}
	if err := m.Reserve("R01", 3); err == nil {
		t.Fatal("over-capacity reserve must fail")
	}
}
