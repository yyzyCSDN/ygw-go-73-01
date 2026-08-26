package device

import (
	"errors"
	"testing"

	"idcpowercooling/internal/model"
)

type okCapSink10 struct{}

func (okCapSink10) Reserve(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink10) Release(rackID string, powerKW float64) error {
	return nil
}

func (okCapSink10) CapacityFor(rackID string) float64 {
	return 10
}

type failAlarmSink struct{}

func (failAlarmSink) ApplyDeviceStates(states map[string]model.Device, seq uint64) error {
	return nil
}

func (failAlarmSink) ApplyDeviceRack(deviceID string, rackID string, seq uint64) error {
	return nil
}

func (failAlarmSink) DeviceRecovered(deviceID string, seq uint64) error {
	return errors.New("writeback failed")
}

func (failAlarmSink) DeviceState(deviceID string) (model.Device, bool) {
	return model.Device{}, false
}

func TestDeviceRecoveryWritebackErrorNotSwallowed(t *testing.T) {
	r := NewRegistry(okCapSink10{}, failAlarmSink{})
	_ = r.RegisterRack("R01")
	_ = r.Register(model.NewDevice("D1", "R01", "a", 2))
	if err := r.Recover("D1", 3); err == nil {
		t.Fatal("recovery writeback failure must be propagated")
	}
}
