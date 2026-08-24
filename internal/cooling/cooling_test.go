package cooling

import (
	"errors"
	"testing"

	"idcpowercooling/internal/model"
)

type testAlarmSink struct {
	calls int
}

func (t *testAlarmSink) NotifyCooling(kind string, rackID string, level string, message string, seq uint64) error {
	t.calls++
	return nil
}

func TestCoolingEvaluate(t *testing.T) {
	sink := &testAlarmSink{}
	m := NewManager(sink)
	_ = m.RegisterUnit(model.NewACUnit("AC01", "R01", "cooler", 22))
	_ = m.RegisterUnit(model.NewACUnit("AC02", "R02", "cooler", 22))
	samples := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 24.5, 55, 1),
		"R02": model.NewEnvSample("R02", 23, 55, 1),
	}
	errs := m.Evaluate(samples, 1)
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	if sink.calls != 1 {
		t.Fatalf("calls = %d", sink.calls)
	}
	unit, _ := m.UnitState("AC01")
	if unit.State != model.UnitStateHighTemp {
		t.Fatalf("state = %s", unit.State)
	}
	unit, _ = m.UnitState("AC02")
	if unit.State != model.UnitStateNormal {
		t.Fatalf("state = %s", unit.State)
	}
}

func TestCoolingSwitchAndRecovery(t *testing.T) {
	sink := &testAlarmSink{}
	m := NewManager(sink)
	_ = m.RegisterUnit(model.NewACUnit("AC01", "R01", "cooler", 22))
	_ = m.RegisterUnit(model.NewACUnit("AC02", "R01", "cooler", 22))
	if err := m.ActivateBackup(5, []string{"AC01", "AC02"}); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplySwitch(4, []string{"AC01"}, model.UnitModeAuto); err == nil {
		t.Fatal("stale switch should fail")
	}
	units := m.UnitsForRack("R01")
	if len(units) != 2 || !units[0].OnBackup() {
		t.Fatalf("units = %+v", units)
	}
	if err := m.Recovery("R01", 6); err != nil {
		t.Fatal(err)
	}
	unit, _ := m.UnitState("AC01")
	if unit.State != model.UnitStateRecovery || unit.Mode != model.UnitModeAuto {
		t.Fatalf("unit = %+v", unit)
	}
	if err := m.SetPoint("R01", 21); err != nil {
		t.Fatal(err)
	}
	unit, _ = m.UnitState("AC01")
	if unit.SetPointC != 21 {
		t.Fatalf("setpoint = %v", unit.SetPointC)
	}
	if m.CurrentSeq() != 6 {
		t.Fatalf("seq = %d", m.CurrentSeq())
	}
}

func TestEvaluateHelpers(t *testing.T) {
	if classifyTemp(23, 22) != model.UnitStateNormal {
		t.Fatal("classify normal wrong")
	}
	if classifyTemp(25, 22) != model.UnitStateHighTemp {
		t.Fatal("classify high-temp wrong")
	}
	if classifyTemp(27, 22) != model.UnitStateDegraded {
		t.Fatal("classify degraded wrong")
	}
	if classifyTemp(20, 22) != model.UnitStateRecovery {
		t.Fatal("classify recovery wrong")
	}
	readings := Summarize(map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 27, 55, 1),
		"R02": {},
	})
	if len(readings) != 1 || !NeedAlarm(readings[0], 25) {
		t.Fatalf("readings = %+v", readings)
	}
	racks := RacksWithAlarm(readings, 25)
	if len(racks) != 1 || racks[0] != "R01" {
		t.Fatalf("racks = %v", racks)
	}
}

func TestRecoveryPlanMerge(t *testing.T) {
	first := RecoveryPlan{RackID: "R01", UnitIDs: []string{"A", "B"}, Seq: 1}
	second := RecoveryPlan{RackID: "R01", UnitIDs: []string{"C"}, Seq: 2}
	merged := MergePlans(first, second)
	if len(merged.UnitIDs) != 3 || merged.Seq != 2 {
		t.Fatalf("merged = %+v", merged)
	}
	stale := MergePlans(second, RecoveryPlan{RackID: "R01", UnitIDs: []string{"D"}, Seq: 1})
	if len(stale.UnitIDs) != 1 || stale.UnitIDs[0] != "C" {
		t.Fatalf("stale merged = %+v", stale)
	}
	units := []model.ACUnit{
		model.NewACUnit("A", "R01", "a", 22).WithState(model.UnitStateDegraded, 1),
		model.NewACUnit("B", "R01", "b", 22),
	}
	plan := BuildRecoveryPlan(units, 3)
	if len(plan.UnitIDs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	attention := UnitsNeedingAttention(units)
	if len(attention) != 1 {
		t.Fatalf("attention = %+v", attention)
	}
}

// failingAlarmSink records calls and always reports a delivery failure,
// standing in for a broken alarm linkage (e.g. a cooling stop triggering a
// notification that cannot be delivered).
type failingAlarmSink struct {
	calls int
}

func (f *failingAlarmSink) NotifyCooling(kind string, rackID string, level string, message string, seq uint64) error {
	f.calls++
	return errAlarmLinkageDown
}

var errAlarmLinkageDown = errors.New("alarm linkage offline")

// TestCoolingEvaluateSurfacesAlarmDeliveryFailure guards the linked-alarm
// path: when NotifyCooling fails, Evaluate must surface that failure in its
// returned errors instead of swallowing it, so the sampling cycle (and the
// HTTP layer) reports the fault.
func TestCoolingEvaluateSurfacesAlarmDeliveryFailure(t *testing.T) {
	sink := &failingAlarmSink{}
	m := NewManager(sink)
	_ = m.RegisterUnit(model.NewACUnit("AC01", "R01", "a", 22))
	samples := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 27, 55, 1), // degraded (27-22=5 >= 4)
	}
	errs := m.Evaluate(samples, 1)
	if len(errs) == 0 {
		t.Fatal("alarm delivery failure must be surfaced in Evaluate errors, not swallowed")
	}
	if sink.calls == 0 {
		t.Fatal("NotifyCooling should have been attempted for a degraded rack")
	}
	found := false
	for _, e := range errs {
		if errors.Is(e, errAlarmLinkageDown) {
			found = true
		}
	}
	if !found {
		t.Fatalf("returned errors must wrap the linkage error, got %v", errs)
	}
}
