package device

import (
	"testing"

	"idcpowercooling/internal/alarm"
	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/model"
)

type okCapSink06 struct{}

func (okCapSink06) Reserve(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink06) Release(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink06) CapacityFor(rackID string) float64 {
	return 10
}

func TestDeviceStateUsesLatestRack(t *testing.T) {
	alarmMgr := alarm.NewManager(dedup.NewStore(16), alarm.NewNotifyLog(8))
	r := NewRegistry(okCapSink06{}, alarmMgr)
	_ = r.RegisterRack("R01")
	_ = r.RegisterRack("R02")
	_ = r.Register(model.NewDevice("D1", "R01", "a", 2))
	if err := r.Move("D1", "R02", 5); err != nil {
		t.Fatal(err)
	}
	rack, ok := alarmMgr.DeviceRack("D1")
	if !ok || rack != "R02" {
		t.Fatalf("alarm table must track latest rack, got %s ok=%v", rack, ok)
	}
}
