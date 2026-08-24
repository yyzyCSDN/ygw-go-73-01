package alarm

import (
	"errors"
	"strings"
	"testing"

	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/model"
)

func TestAlarmNotifyAndAck(t *testing.T) {
	store := dedup.NewStore(16)
	notes := NewNotifyLog(8)
	m := NewManager(store, notes)
	seq := m.NextSeq()
	if err := m.Notify(model.AlarmKindTemp, "R01", "", model.AlarmLevelWarning, "hot", seq); err != nil {
		t.Fatal(err)
	}
	if notes.Count() != 1 {
		t.Fatalf("notes = %d", notes.Count())
	}
	if err := m.Notify(model.AlarmKindTemp, "R01", "", model.AlarmLevelWarning, "hot", seq); err != nil {
		t.Fatal(err)
	}
	if notes.Count() != 1 {
		t.Fatalf("dedup failed: notes = %d", notes.Count())
	}
	alarms := m.AlarmList()
	if len(alarms) != 1 {
		t.Fatalf("alarms = %d", len(alarms))
	}
	if err := m.Ack(alarms[0].ID); err != nil {
		t.Fatal(err)
	}
	alarm, err := m.AlarmByID(alarms[0].ID)
	if err != nil || alarm.State != model.AlarmStateAcked {
		t.Fatalf("alarm = %+v err = %v", alarm, err)
	}
	if err := m.NotifyDevice(model.AlarmKindDevice, "", "D1", model.AlarmLevelCritical, "down", m.NextSeq()); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyDeviceStates(map[string]model.Device{"D1": model.NewDevice("D1", "R01", "a", 2)}, m.NextSeq()); err != nil {
		t.Fatal(err)
	}
	if err := m.DeviceRecovered("D1", m.NextSeq()); err != nil {
		t.Fatal(err)
	}
}

func TestAlarmReadingsAndDeviceStates(t *testing.T) {
	store := dedup.NewStore(16)
	m := NewManager(store, NewNotifyLog(8))
	samples := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 25, 50, 1),
		"R02": model.NewEnvSample("R02", 24, 50, 1),
	}
	if err := m.ApplyReadings(samples, 1); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyReadings(map[string]model.EnvSample{"R01": model.NewEnvSample("R01", 20, 40, 0)}, 0); err != nil {
		t.Fatal(err)
	}
	sample, ok := m.RackState("R02")
	if !ok || sample.RackID != "R02" {
		t.Fatalf("rack state = %+v ok = %v", sample, ok)
	}
	devA := model.NewDevice("D1", "R01", "a", 2).WithOnline(false, 3)
	devB := model.NewDevice("D2", "R02", "b", 2).WithOnline(false, 3)
	if err := m.ApplyDeviceStates(map[string]model.Device{"D1": devA, "D2": devB}, 3); err != nil {
		t.Fatal(err)
	}
	got, ok := m.DeviceState("D1")
	if !ok || got.Online {
		t.Fatalf("device = %+v ok = %v", got, ok)
	}
	if err := m.ApplyDeviceRack("D1", "R03", 4); err != nil {
		t.Fatal(err)
	}
	rack, ok := m.DeviceRack("D1")
	if !ok || rack != "R03" {
		t.Fatalf("rack = %s ok = %v", rack, ok)
	}
}

type testReader struct {
	sample *model.EnvSample
}

func (t *testReader) Read(rackID string) (*model.EnvSample, bool) {
	if t.sample == nil {
		return nil, false
	}
	return t.sample, true
}

type testDevReader struct {
	dev model.Device
}

func (t *testDevReader) State(deviceID string) (model.Device, error) {
	return t.dev, nil
}

func TestAlarmEvaluateRack(t *testing.T) {
	store := dedup.NewStore(16)
	m := NewManager(store, NewNotifyLog(8))
	hot := model.NewEnvSample("R01", 31, 55, 1)
	m.SetEnvReader(&testReader{sample: &hot})
	if err := m.EvaluateRack("R01"); err != nil {
		t.Fatal(err)
	}
	if len(m.AlarmList()) != 1 {
		t.Fatalf("alarms = %d", len(m.AlarmList()))
	}
	m.SetEnvReader(&testReader{sample: nil})
	if err := m.EvaluateRack("R02"); err != nil {
		t.Fatal(err)
	}
	dev := model.NewDevice("D1", "R01", "a", 2)
	m.SetDeviceReader(&testDevReader{dev: dev})
	got, ok := m.DeviceState("D1")
	if !ok || got.ID != "D1" {
		t.Fatalf("device = %+v ok = %v", got, ok)
	}
}

func TestRecoveryAfterRestart(t *testing.T) {
	store := dedup.NewStore(16)
	m := NewManager(store, NewNotifyLog(8))
	snapshot := &model.DeviceSnapshot{
		Seq: 5,
		Devices: map[string]model.Device{
			"D1": model.NewDevice("D1", "R01", "a", 2).WithHealthy(false, 5),
			"D2": model.NewDevice("D2", "R02", "b", 2).WithHealthy(true, 5),
		},
	}
	if err := m.RecoverAfterRestart(snapshot); err != nil {
		t.Fatal(err)
	}
	alarms := m.AlarmList()
	if len(alarms) != 1 || alarms[0].DeviceID != "D1" {
		t.Fatalf("alarms = %+v", alarms)
	}
	if err := m.RecoverAfterRestart(&model.DeviceSnapshot{Seq: 4, Devices: map[string]model.Device{"D1": model.NewDevice("D1", "R01", "a", 2).WithHealthy(false, 4)}}); err != nil {
		t.Fatal(err)
	}
	if len(m.AlarmList()) != 1 {
		t.Fatalf("stale recovery re-raised: %+v", m.AlarmList())
	}
	if StaleSnapshot(&model.DeviceSnapshot{Seq: 5}, &model.DeviceSnapshot{Seq: 4}) != true {
		t.Fatal("stale snapshot check wrong")
	}
	recovered := RecoveredDeviceIDs(snapshot)
	if len(recovered) != 1 || recovered[0] != "D2" {
		t.Fatalf("recovered = %v", recovered)
	}
	active := ActiveDeviceIDs(snapshot)
	if len(active) != 1 || active[0] != "D1" {
		t.Fatalf("active = %v", active)
	}
	if AlarmKey("temp", "R01", "") != "R01:temp" || AlarmID("temp", "R01", "D1", 2) == "" {
		t.Fatal("alarm key helpers wrong")
	}
	if TempLevel(20, 26) != "" || TempLevel(28, 26) != model.AlarmLevelWarning || TempLevel(31, 26) != model.AlarmLevelCritical {
		t.Fatal("temp level wrong")
	}
	needed := RackIDsNeedingAlarm(map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 28, 50, 1),
		"R02": model.NewEnvSample("R02", 20, 50, 1),
	}, 26)
	if len(needed) != 1 || needed[0] != "R01" {
		t.Fatalf("needed = %v", needed)
	}
}

// failingNotifier reports a delivery failure on every Send and counts how
// many attempts were made against it.
type failingNotifier struct {
	calls    int
	failErr error
}

func (f *failingNotifier) Send(kind string, rackID string, deviceID string, level string, message string) error {
	f.calls++
	return f.failErr
}

// TestAlarmNotifyFailureReportsAndRetries guards the linked-alarm delivery
// path (e.g. a cooling stop raising room temperature). When Send keeps
// failing, the error must be reported (not swallowed) and retried up to
// notifyMaxAttempts. Crucially the dedup entry must NOT be marked, so the
// next cycle reattempts — guaranteeing the fault does not go unnoticed.
func TestAlarmNotifyFailureReportsAndRetries(t *testing.T) {
	store := dedup.NewStore(16)
	notifier := &failingNotifier{failErr: errors.New("linkage offline")}
	m := NewManager(store, notifier)

	err := m.Notify(model.AlarmKindTemp, "R01", "", model.AlarmLevelCritical, "rack R01 overheating", m.NextSeq())
	if err == nil {
		t.Fatal("delivery failure must be reported, not swallowed")
	}
	if !errors.Is(err, ErrNotifier) {
		t.Fatalf("error must wrap ErrNotifier, got %v", err)
	}
	if !strings.Contains(err.Error(), "linkage offline") {
		t.Fatalf("underlying cause lost in error: %v", err)
	}
	if notifier.calls != notifyMaxAttempts {
		t.Fatalf("expected %d delivery attempts, got %d", notifyMaxAttempts, notifier.calls)
	}
	// Dedup must remain unmarked so the next sampling cycle can reattempt.
	if store.Size() != 0 {
		t.Fatalf("dedup must not be marked on failure, size = %d", store.Size())
	}
	// The alarm must still be persisted so it is visible in AlarmList()
	// even while delivery is failing — someone can see it via the console/API.
	alarms := m.AlarmList()
	if len(alarms) != 1 || !alarms[0].Active() {
		t.Fatalf("alarm should be persisted and active, got %+v", alarms)
	}

	// Second cycle reattempts the same alarm key because dedup was not marked.
	if err := m.Notify(model.AlarmKindTemp, "R01", "", model.AlarmLevelCritical, "rack R01 overheating", m.NextSeq()); err == nil {
		t.Fatal("second cycle should also report failure while notifier is down")
	}
	if notifier.calls != 2*notifyMaxAttempts {
		t.Fatalf("expected %d total attempts after reattempt, got %d", 2*notifyMaxAttempts, notifier.calls)
	}
}

// flakyNotifier fails for the first attempts then succeeds, proving the
// synchronous retry recovers a transient linkage failure in-cycle.
type flakyNotifier struct {
	calls    int
	succeedAfter int
	entries  []Notification
}

func (f *flakyNotifier) Send(kind string, rackID string, deviceID string, level string, message string) error {
	defer func() { f.calls++ }()
	if f.calls < f.succeedAfter {
		return errors.New("transient linkage error")
	}
	f.entries = append(f.entries, Notification{Kind: kind, RackID: rackID, Level: level, Message: message})
	return nil
}

func TestAlarmNotifyRetryRecoversTransient(t *testing.T) {
	store := dedup.NewStore(16)
	notifier := &flakyNotifier{succeedAfter: 2}
	m := NewManager(store, notifier)

	if err := m.Notify(model.AlarmKindTemp, "R01", "", model.AlarmLevelCritical, "hot", m.NextSeq()); err != nil {
		t.Fatalf("transient failure should be recovered by retry: %v", err)
	}
	if notifier.calls != 3 {
		t.Fatalf("expected 3 attempts to recover, got %d", notifier.calls)
	}
	if len(notifier.entries) != 1 {
		t.Fatalf("notification should be delivered exactly once, got %d", len(notifier.entries))
	}
	// After successful delivery the dedup entry IS marked, so a repeat with
	// the same seq is suppressed.
	if store.Size() != 1 {
		t.Fatalf("dedup should be marked after success, size = %d", store.Size())
	}
}
