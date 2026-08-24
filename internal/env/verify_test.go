package env

import (
	"testing"

	"idcpowercooling/internal/alarm"
	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/model"
)

func TestEnvNotOverwrittenByStaleSnapshot(t *testing.T) {
	store := dedup.NewStore(16)
	alarmMgr := alarm.NewManager(store, alarm.NewNotifyLog(8))
	sampler := NewSampler([]string{"R01", "R02"}, NewProvider(4), alarmMgr)
	first := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 25, 50, 1),
		"R02": model.NewEnvSample("R02", 24, 50, 1),
	}
	if err := sampler.ApplyReadings(first, 1); err != nil {
		t.Fatal(err)
	}
	stale := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 20, 40, 0),
	}
	if err := sampler.ApplyReadings(stale, 0); err != nil {
		t.Fatal(err)
	}
	if sample, ok := alarmMgr.RackState("R02"); !ok || sample.Seq != 1 {
		t.Fatalf("boundary rack R02 must keep latest reading, got %+v ok=%v", sample, ok)
	}
	if sample, ok := alarmMgr.RackState("R01"); !ok || sample.Seq != 1 {
		t.Fatalf("R01 must keep latest reading, got %+v ok=%v", sample, ok)
	}
}
