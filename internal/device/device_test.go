package device

import (
	"testing"

	"idcpowercooling/internal/model"
)

type testCapSink struct {
	capacity map[string]float64
	used     map[string]float64
}

func newTestCapSink() *testCapSink {
	return &testCapSink{capacity: map[string]float64{"R01": 10, "R02": 8}, used: make(map[string]float64)}
}

func (t *testCapSink) Reserve(rackID string, powerKW float64) error {
	if t.used[rackID]+powerKW > t.capacity[rackID] {
		return ErrCapacity
	}
	t.used[rackID] += powerKW
	return nil
}

func (t *testCapSink) Release(rackID string, powerKW float64) error {
	t.used[rackID] -= powerKW
	return nil
}

func (t *testCapSink) CapacityFor(rackID string) float64 {
	return t.capacity[rackID]
}

type testDevAlarm struct {
	states      map[string]model.Device
	racks       map[string]string
	recovered   map[string]bool
	failRecover bool
}

func newTestDevAlarm() *testDevAlarm {
	return &testDevAlarm{states: make(map[string]model.Device), racks: make(map[string]string), recovered: make(map[string]bool)}
}

func (t *testDevAlarm) ApplyDeviceStates(states map[string]model.Device, seq uint64) error {
	for id, dev := range states {
		t.states[id] = dev
		t.racks[id] = dev.RackID
	}
	return nil
}

func (t *testDevAlarm) ApplyDeviceRack(deviceID string, rackID string, seq uint64) error {
	t.racks[deviceID] = rackID
	if dev, ok := t.states[deviceID]; ok {
		dev.RackID = rackID
		t.states[deviceID] = dev
	}
	return nil
}

func (t *testDevAlarm) DeviceRecovered(deviceID string, seq uint64) error {
	if t.failRecover {
		return ErrCapacity
	}
	t.recovered[deviceID] = true
	return nil
}

func (t *testDevAlarm) DeviceState(deviceID string) (model.Device, bool) {
	dev, ok := t.states[deviceID]
	return dev, ok
}

func TestDeviceLifecycle(t *testing.T) {
	capSink := newTestCapSink()
	alarm := newTestDevAlarm()
	r := NewRegistry(capSink, alarm)
	_ = r.RegisterRack("R01")
	_ = r.RegisterRack("R02")
	dev := model.NewDevice("D1", "R01", "web", 2)
	if err := r.Register(dev); err != nil {
		t.Fatal(err)
	}
	got, err := r.State("D1")
	if err != nil || got.ID != "D1" {
		t.Fatalf("device = %+v err = %v", got, err)
	}
	if _, err := r.State("missing"); err == nil {
		t.Fatal("missing device should fail")
	}
	if _, err := r.RackOf("D1"); err != nil {
		t.Fatal(err)
	}
	if err := r.Move("D1", "R02", 5); err != nil {
		t.Fatal(err)
	}
	if alarm.racks["D1"] != "R02" {
		t.Fatalf("alarm rack = %s", alarm.racks["D1"])
	}
	if err := r.Recover("D1", 6); err != nil {
		t.Fatal(err)
	}
	if !alarm.recovered["D1"] {
		t.Fatal("recovery writeback missing")
	}
	if r.HealthyCount() != 1 {
		t.Fatalf("healthy = %d", r.HealthyCount())
	}
	if len(r.Devices()) != 1 {
		t.Fatalf("devices = %d", len(r.Devices()))
	}
	snapshot := r.LatestSnapshot()
	if snapshot == nil || len(snapshot.Devices) != 1 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestDevicePoll(t *testing.T) {
	capSink := newTestCapSink()
	alarm := newTestDevAlarm()
	r := NewRegistry(capSink, alarm)
	_ = r.RegisterRack("R01")
	_ = r.RegisterRack("R02")
	_ = r.Register(model.NewDevice("D1", "R01", "a", 2))
	_ = r.Register(model.NewDevice("D2", "R02", "b", 2))
	if err := r.Poll(map[string]bool{"D1": false, "D2": false}, 3); err != nil {
		t.Fatal(err)
	}
	if err := r.Poll(map[string]bool{"D1": true}, 4); err != nil {
		t.Fatal(err)
	}
	if err := r.Poll(map[string]bool{"D1": false}, 3); err == nil {
		t.Fatal("stale poll should fail")
	}
	if err := r.PollStates([]string{"D1"}, 5); err != nil {
		t.Fatal(err)
	}
	dev, _ := r.State("D1")
	if !dev.Online {
		t.Fatal("D1 should be online")
	}
}

func TestDevicePollRetainsUnpolledState(t *testing.T) {
	capSink := newTestCapSink()
	alarm := newTestDevAlarm()
	r := NewRegistry(capSink, alarm)
	_ = r.RegisterRack("R01")
	_ = r.Register(model.NewDevice("D1", "R01", "a", 2))
	_ = r.Register(model.NewDevice("D2", "R01", "b", 2))
	// Both devices go offline.
	if err := r.Poll(map[string]bool{"D1": false, "D2": false}, 3); err != nil {
		t.Fatal(err)
	}
	// A later poll only reports D1; D2 must stay offline rather than revert
	// to a stale (online) snapshot value.
	if err := r.Poll(map[string]bool{"D1": true}, 4); err != nil {
		t.Fatal(err)
	}
	dev, ok := alarm.DeviceState("D2")
	if !ok {
		t.Fatal("D2 state missing from alarm writeback")
	}
	if dev.Online {
		t.Fatalf("D2 online state reverted by stale snapshot: %+v", dev)
	}
	// The boundary snapshot written back must reflect the latest device state.
	snapshot := r.LatestSnapshot()
	if snapshot == nil || snapshot.Seq != 4 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if snapDev := snapshot.Devices["D2"]; snapDev.Online {
		t.Fatalf("snapshot D2 stale: %+v", snapDev)
	}
}

func TestDeviceRecoveryError(t *testing.T) {
	capSink := newTestCapSink()
	alarm := newTestDevAlarm()
	alarm.failRecover = true
	r := NewRegistry(capSink, alarm)
	_ = r.RegisterRack("R01")
	_ = r.Register(model.NewDevice("D1", "R01", "a", 2))
	if err := r.Recover("D1", 5); err == nil {
		t.Fatal("recover writeback error must be propagated")
	}
}
