package device

import (
	"testing"

	"idcpowercooling/internal/alarm"
	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/model"
)

type okCapSink struct{}

func (okCapSink) Reserve(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink) Release(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink) CapacityFor(rackID string) float64 {
	return 10
}

func TestDevicePollNotOverwrittenByStaleSnapshot(t *testing.T) {
	alarmMgr := alarm.NewManager(dedup.NewStore(16), alarm.NewNotifyLog(8))
	r := NewRegistry(okCapSink{}, alarmMgr)
	_ = r.RegisterRack("R01")
	_ = r.RegisterRack("R02")
	_ = r.Register(model.NewDevice("D1", "R01", "a", 2))
	_ = r.Register(model.NewDevice("D2", "R02", "b", 2))
	if err := r.Poll(map[string]bool{"D1": false}, 3); err != nil {
		t.Fatal(err)
	}
	if err := r.Poll(map[string]bool{"D2": false}, 4); err != nil {
		t.Fatal(err)
	}
	dev, ok := alarmMgr.DeviceState("D1")
	if !ok || dev.Online {
		t.Fatalf("boundary device D1 must keep offline from latest poll, got %+v ok=%v", dev, ok)
	}
	dev, ok = alarmMgr.DeviceState("D2")
	if !ok || dev.Online {
		t.Fatalf("D2 must be offline, got %+v ok=%v", dev, ok)
	}
}
