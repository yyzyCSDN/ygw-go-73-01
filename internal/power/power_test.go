package power

import (
	"testing"

	"idcpowercooling/internal/model"
)

type testCoolingSink struct {
	switches int
	units    map[string][]model.ACUnit
	lastSeq  uint64
}

func (t *testCoolingSink) ApplySwitch(seq uint64, unitIDs []string, state string) error {
	t.switches++
	t.lastSeq = seq
	return nil
}

func (t *testCoolingSink) UnitsForRack(rackID string) []model.ACUnit {
	return t.units[rackID]
}

type testPowerAlarm struct {
	calls int
}

func (t *testPowerAlarm) NotifyPower(kind string, rackID string, level string, message string, seq uint64) error {
	t.calls++
	return nil
}

func TestPowerTransitions(t *testing.T) {
	sink := &testCoolingSink{units: map[string][]model.ACUnit{
		"R01": {model.NewACUnit("AC01", "R01", "a", 22)},
		"R02": {model.NewACUnit("AC02", "R02", "b", 22)},
	}}
	alarm := &testPowerAlarm{}
	m := NewManager(sink, alarm)
	_ = m.RegisterUPS(model.NewUPSUnit("UPS01", "R01", "ups-a", 3))
	_ = m.RegisterUPS(model.NewUPSUnit("UPS02", "R02", "ups-b", 3))
	if m.State() != model.PowerStateUtility {
		t.Fatalf("state = %s", m.State())
	}
	seq := m.NextSeq()
	if err := m.OnUtilityLost(seq); err != nil {
		t.Fatal(err)
	}
	if m.State() != model.PowerStateOnBattery {
		t.Fatalf("state = %s", m.State())
	}
	if len(m.RacksOnBattery()) != 2 {
		t.Fatalf("racks = %v", m.RacksOnBattery())
	}
	if !m.BackupCoverage()["R01"] {
		t.Fatal("R01 should be covered")
	}
	if err := m.OnUtilityLost(seq + 1); err == nil {
		t.Fatal("double loss should fail")
	}
	if err := m.OnUtilityRestored(seq + 1); err != nil {
		t.Fatal(err)
	}
	if err := m.CompleteRestore(seq + 2); err != nil {
		t.Fatal(err)
	}
	if m.State() != model.PowerStateUtility {
		t.Fatalf("state = %s", m.State())
	}
}

func TestPowerUPSHelpers(t *testing.T) {
	sink := &testCoolingSink{units: map[string][]model.ACUnit{}}
	m := NewManager(sink, &testPowerAlarm{})
	_ = m.RegisterUPS(model.NewUPSUnit("UPS01", "R01", "ups-a", 3))
	ups, err := m.UPSState("UPS01")
	if err != nil || ups.ID != "UPS01" {
		t.Fatalf("ups = %+v err = %v", ups, err)
	}
	rack, err := m.UPSForRack("R01")
	if err != nil || rack != "UPS01" {
		t.Fatalf("rack ups = %s err = %v", rack, err)
	}
	_ = m.SetUPSHealth("UPS01", false)
	if m.HealthyUPSCount() != 0 {
		t.Fatal("healthy count wrong")
	}
	if _, err := m.UPSState("missing"); err == nil {
		t.Fatal("missing ups should fail")
	}
	if _, err := m.UPSForRack("missing"); err == nil {
		t.Fatal("missing rack should fail")
	}
}

func TestSwitchPlan(t *testing.T) {
	unitsByRack := map[string][]model.ACUnit{
		"R01": {model.NewACUnit("AC01", "R01", "a", 22), model.NewACUnit("AC02", "R01", "b", 22)},
		"R02": {model.NewACUnit("AC03", "R02", "c", 22)},
	}
	plan := BuildSwitchPlan(3, []string{"R01", "R02"}, unitsByRack, model.UnitModeBackup)
	if len(plan.UnitIDs) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	ids := UnitIDsForRacks([]string{"R01", "R02"}, unitsByRack)
	if len(ids) != 2 {
		t.Fatalf("ids = %v", ids)
	}
	coverage := RackCoverageForPlan(plan, unitsByRack)
	if !coverage["R01"] || !coverage["R02"] {
		t.Fatalf("coverage = %v", coverage)
	}
	missing := MissingRacks([]string{"R01", "R03"}, coverage)
	if len(missing) != 1 || missing[0] != "R03" {
		t.Fatalf("missing = %v", missing)
	}
}
