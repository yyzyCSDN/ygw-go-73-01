package service

import (
	"testing"

	"idcpowercooling/internal/model"
)

func TestServiceSamplingCycle(t *testing.T) {
	svc := mustService(t)
	if err := svc.RunSamplingCycle(1); err != nil {
		t.Fatal(err)
	}
	racks := svc.RackStats()
	if len(racks) != 6 {
		t.Fatalf("racks = %d", len(racks))
	}
	if svc.OpenSessions() != 0 {
		t.Fatalf("open = %d", svc.OpenSessions())
	}
	if svc.SampleWriteback(2).Seq != 2 {
		t.Fatalf("writeback = %+v", svc.SampleWriteback(2))
	}
	if len(svc.Notifications()) == 0 {
		t.Fatal("no notifications after cycle")
	}
}

func TestServicePowerFlows(t *testing.T) {
	svc := mustService(t)
	if err := svc.UtilityLost(10); err != nil {
		t.Fatal(err)
	}
	state, healthy := svc.PowerStatus()
	if state != model.PowerStateOnBattery {
		t.Fatalf("state = %s", state)
	}
	if healthy != 6 {
		t.Fatalf("healthy = %d", healthy)
	}
	if err := svc.UtilityRestored(11); err != nil {
		t.Fatal(err)
	}
	state, _ = svc.PowerStatus()
	if state != model.PowerStateUtility {
		t.Fatalf("state = %s", state)
	}
	if err := svc.RecoverAfterRestart(12); err != nil {
		t.Fatal(err)
	}
}

func TestServiceCapacityAndDevices(t *testing.T) {
	svc := mustService(t)
	if err := svc.RunSamplingCycle(2); err != nil {
		t.Fatal(err)
	}
	if err := svc.RackCapacityChange("R01", 20); err != nil {
		t.Fatal(err)
	}
	plan, err := svc.CapacityPlan("R01", 8)
	if err != nil || !plan.Approved {
		t.Fatalf("plan = %+v err = %v", plan, err)
	}
	if err := svc.RegisterDevice(model.NewDevice("NEW01", "R01", "new", 5)); err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveDevice("NEW01", "R02", 20); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecoverDevice("NEW01", 21); err != nil {
		t.Fatal(err)
	}
	if err := svc.ApplySwitchResult(30, []string{"AC01"}, model.UnitModeBackup); err != nil {
		t.Fatal(err)
	}
	if len(svc.CoolingHealth()) == 0 {
		t.Fatal("cooling health empty")
	}
	if len(svc.DedupStats()) == 0 {
		t.Fatal("dedup stats empty")
	}
	keys := svc.SortedDedupKeys()
	_ = keys
	normalized := svc.NormalizedDedupKey("R01:Temp")
	if normalized != "r01:temp" {
		t.Fatalf("normalized = %s", normalized)
	}
	if len(svc.RackIDs()) != 6 {
		t.Fatalf("rack ids = %v", svc.RackIDs())
	}
	if removed := svc.PruneDedup(999999); removed < 0 {
		t.Fatalf("prune = %d", removed)
	}
}

func mustService(t *testing.T) *Service {
	t.Helper()
	racks := []string{"R01", "R02", "R03", "R04", "R05", "R06"}
	capacity := map[string]float64{"R01": 10, "R02": 10, "R03": 8, "R04": 8, "R05": 6, "R06": 6}
	units := []model.ACUnit{
		model.NewACUnit("AC01", "R01", "a1", 22),
		model.NewACUnit("AC02", "R01", "a2", 22),
		model.NewACUnit("AC03", "R02", "b1", 22),
		model.NewACUnit("AC04", "R02", "b2", 22),
		model.NewACUnit("AC05", "R03", "c1", 23),
		model.NewACUnit("AC06", "R03", "c2", 23),
		model.NewACUnit("AC07", "R04", "d1", 23),
		model.NewACUnit("AC08", "R04", "d2", 23),
		model.NewACUnit("AC09", "R05", "e1", 24),
		model.NewACUnit("AC10", "R06", "f1", 24),
	}
	ups := []model.UPSUnit{
		model.NewUPSUnit("UPS01", "R01", "u1", 3),
		model.NewUPSUnit("UPS02", "R02", "u2", 3),
		model.NewUPSUnit("UPS03", "R03", "u3", 2),
		model.NewUPSUnit("UPS04", "R04", "u4", 2),
		model.NewUPSUnit("UPS05", "R05", "u5", 2),
		model.NewUPSUnit("UPS06", "R06", "u6", 2),
	}
	svc, err := New(Options{Racks: racks, RackCapacity: capacity, Units: units, UPSes: ups, MaxOpen: 8})
	if err != nil {
		t.Fatal(err)
	}
	for _, rackID := range racks {
		if err := svc.RegisterDevice(model.NewDevice("SRV-"+rackID, rackID, "srv", 1.5)); err != nil {
			t.Fatal(err)
		}
	}
	return svc
}
