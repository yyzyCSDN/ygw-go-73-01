package alarm

import (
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

// TestBoundaryRackSurvivesPartialReadings reproduces the field symptom: after
// sampling, a boundary rack's temperature still shows empty in the state table.
// The cause was ApplyReadings replacing the whole rackState map with a partial
// sampling snapshot, erasing racks absent from that round. Merge must be
// latest-wins so a boundary rack keeps its most recent sample.
func TestBoundaryRackSurvivesPartialReadings(t *testing.T) {
	store := dedup.NewStore(16)
	m := NewManager(store, NewNotifyLog(8))
	full := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 25, 50, 1),
		"R06": model.NewEnvSample("R06", 27, 55, 1), // boundary rack, over temp
	}
	if err := m.ApplyReadings(full, 1); err != nil {
		t.Fatal(err)
	}
	// A later partial round omits the boundary rack; it must not be erased.
	if err := m.ApplyReadings(map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 20, 40, 2),
	}, 2); err != nil {
		t.Fatal(err)
	}
	edge, ok := m.RackState("R06")
	if !ok || !edge.Collected || edge.TempC != 27 {
		t.Fatalf("boundary rack R06 lost from state table: %+v ok=%v", edge, ok)
	}
	r01, _ := m.RackState("R01")
	if r01.TempC != 20 || r01.Seq != 2 {
		t.Fatalf("R01 not updated to latest: %+v", r01)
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
