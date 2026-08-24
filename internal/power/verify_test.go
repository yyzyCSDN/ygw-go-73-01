package power

import (
	"testing"

	"idcpowercooling/internal/cooling"
	"idcpowercooling/internal/model"
)

type okAlarmSink struct{}

func (okAlarmSink) NotifyCooling(kind string, rackID string, level string, message string, seq uint64) error {
	return nil
}

type okPowerAlarm struct{}

func (okPowerAlarm) NotifyPower(kind string, rackID string, level string, message string, seq uint64) error {
	return nil
}

func TestRedundancyKeepsLatestSequence(t *testing.T) {
	cool := cooling.NewManager(okAlarmSink{})
	_ = cool.RegisterUnit(model.NewACUnit("AC01", "R01", "a", 22))
	_ = cool.RegisterUnit(model.NewACUnit("AC02", "R01", "b", 22))
	m := NewManager(cool, okPowerAlarm{})
	_ = m.RegisterUPS(model.NewUPSUnit("UPS01", "R01", "u", 3))
	if err := m.OnUtilityLost(1); err != nil {
		t.Fatal(err)
	}
	if err := m.ReportSwitchResult(0, []string{"AC01"}, model.UnitModeAuto); err == nil {
		t.Fatal("stale switch result must be rejected")
	}
	unit, err := cool.UnitState("AC01")
	if err != nil {
		t.Fatal(err)
	}
	if !unit.OnBackup() {
		t.Fatal("boundary unit must stay on backup after stale writeback")
	}
}
