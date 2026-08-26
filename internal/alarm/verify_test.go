package alarm

import (
	"testing"

	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/device"
	"idcpowercooling/internal/model"
)

type okCapSink09 struct{}

func (okCapSink09) Reserve(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink09) Release(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink09) CapacityFor(rackID string) float64 {
	return 10
}

func TestAlarmRecoveryUsesLatestDeviceSnapshot(t *testing.T) {
	notes := NewNotifyLog(32)
	m := NewManager(dedup.NewStore(32), notes)
	reg := device.NewRegistry(okCapSink09{}, m)
	_ = reg.RegisterRack("R01")
	_ = reg.Register(model.NewDevice("D1", "R01", "a", 2))
	if err := reg.MarkUnhealthy("D1", 2); err != nil {
		t.Fatal(err)
	}
	if err := m.RecoverAfterRestart(reg.LatestSnapshot()); err != nil {
		t.Fatal(err)
	}
	if notes.Count() != 1 {
		t.Fatalf("first recovery should raise one alarm, notes=%d", notes.Count())
	}
	if err := reg.Recover("D1", 3); err != nil {
		t.Fatal(err)
	}
	if err := m.RecoverAfterRestart(reg.LatestSnapshot()); err != nil {
		t.Fatal(err)
	}
	if notes.Count() != 1 {
		t.Fatalf("recovered device must not be re-reported, notes=%d", notes.Count())
	}
}
