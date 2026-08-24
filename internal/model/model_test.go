package model

import "testing"

func TestRackCapacity(t *testing.T) {
	rack := NewRack("R01", "rack-a", "zone-1", 10)
	if rack.FreeKW() != 10 {
		t.Fatalf("free = %v", rack.FreeKW())
	}
	rack.UsedKW = 8
	if rack.Utilization() != 0.8 {
		t.Fatalf("utilization = %v", rack.Utilization())
	}
	if rack.Overloaded() {
		t.Fatal("rack should not be overloaded")
	}
	rack.UsedKW = 12
	if !rack.Overloaded() {
		t.Fatal("rack should be overloaded")
	}
	if rack.FreeKW() != 0 {
		t.Fatalf("free = %v", rack.FreeKW())
	}
}

func TestDeviceHelpers(t *testing.T) {
	dev := NewDevice("D1", "R01", "web-01", 2.5)
	if dev.OnlineState() != DeviceOnline {
		t.Fatalf("state = %s", dev.OnlineState())
	}
	dev = dev.WithOnline(false, 3)
	if dev.OnlineState() != DeviceOffline || dev.Seq != 3 {
		t.Fatalf("state = %s seq = %d", dev.OnlineState(), dev.Seq)
	}
	dev = dev.WithRack("R02", 4)
	if dev.RackID != "R02" || dev.Seq != 4 {
		t.Fatalf("rack = %s seq = %d", dev.RackID, dev.Seq)
	}
	dev = dev.WithHealthy(false, 5)
	if dev.Healthy || dev.Seq != 5 {
		t.Fatalf("healthy = %v seq = %d", dev.Healthy, dev.Seq)
	}
}

func TestSampleAndUnit(t *testing.T) {
	sample := NewEnvSample("R01", 25.5, 60, 7)
	if !sample.HighTemp(24) || sample.HighHumidity(80) || !sample.Collected {
		t.Fatal("sample flags wrong")
	}
	older := NewEnvSample("R01", 24, 55, 6)
	if !older.StaleThan(sample) {
		t.Fatal("older sample should be stale")
	}
	unit := NewACUnit("AC01", "R01", "cooler", 22)
	if unit.OnBackup() {
		t.Fatal("unit should not be on backup by default")
	}
	unit = unit.WithMode(UnitModeBackup, 9)
	if !unit.OnBackup() || unit.SwitchSeq != 9 {
		t.Fatal("unit backup mode wrong")
	}
	unit = unit.WithState(UnitStateHighTemp, 10)
	if unit.State != UnitStateHighTemp {
		t.Fatalf("state = %s", unit.State)
	}
	unit = unit.WithTemp(28, 11)
	if unit.LastTempC != 28 {
		t.Fatalf("temp = %v", unit.LastTempC)
	}
}

func TestAlarmAndUPS(t *testing.T) {
	alarm := NewAlarm("a1", "R01", "D1", AlarmKindTemp, AlarmLevelWarning, "hot", 1)
	if !alarm.Active() || alarm.Key() != "D1:temp" {
		t.Fatalf("alarm key = %s active = %v", alarm.Key(), alarm.Active())
	}
	alarm = alarm.WithState(AlarmStateAcked)
	if alarm.Active() {
		t.Fatal("alarm should not be active")
	}
	ups := NewUPSUnit("U1", "R01", "ups-a", 3)
	if ups.OnBattery() {
		t.Fatal("ups should be on utility")
	}
	ups = ups.WithState(PowerStateOnBattery)
	if !ups.OnBattery() {
		t.Fatal("ups should be on battery")
	}
	ups = ups.WithHealth(false)
	if ups.Healthy {
		t.Fatal("ups should be unhealthy")
	}
}
