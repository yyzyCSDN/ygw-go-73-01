package env

import (
	"testing"

	"idcpowercooling/internal/model"
)

type testEnvAlarm struct {
	readings map[string]model.EnvSample
}

func (t *testEnvAlarm) ApplyReadings(samples map[string]model.EnvSample, seq uint64) error {
	for rackID, sample := range samples {
		t.readings[rackID] = sample
	}
	return nil
}

func (t *testEnvAlarm) RackState(rackID string) (model.EnvSample, bool) {
	sample, ok := t.readings[rackID]
	return sample, ok
}

func TestEnvCollectAndRead(t *testing.T) {
	sink := &testEnvAlarm{readings: make(map[string]model.EnvSample)}
	provider := NewProvider(4)
	sampler := NewSampler([]string{"R01", "R02"}, provider, sink)
	_ = sampler.RegisterRack("R03")
	samples, err := sampler.Collect(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 3 {
		t.Fatalf("samples = %d", len(samples))
	}
	if provider.OpenCount() != 0 {
		t.Fatalf("open = %d", provider.OpenCount())
	}
	values := make(map[string]model.EnvSample)
	for rackID, ptr := range samples {
		values[rackID] = *ptr
	}
	if err := sampler.ApplyReadings(values, 1); err != nil {
		t.Fatal(err)
	}
	sample, ok := sampler.Read("R01")
	if !ok || sample == nil || !sample.Collected {
		t.Fatalf("read = %+v ok = %v", sample, ok)
	}
	value, err := sampler.SampleFor("R01")
	if err != nil || value.RackID != "R01" {
		t.Fatalf("value = %+v err = %v", value, err)
	}
	missing, ok := sampler.Read("R99")
	if ok || missing == nil {
		t.Fatalf("missing read should be non-nil empty with ok=false, got %+v ok=%v", missing, ok)
	}
	if _, err := sampler.SampleFor("R99"); err == nil {
		t.Fatal("missing SampleFor should fail")
	}
}

func TestEnvSnapshotMerge(t *testing.T) {
	sink := &testEnvAlarm{readings: make(map[string]model.EnvSample)}
	sampler := NewSampler([]string{"R01", "R02"}, NewProvider(2), sink)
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
	snapshot := sampler.Snapshot()
	if len(snapshot) != 2 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if sink.readings["R01"].Seq != 1 {
		t.Fatalf("readings = %+v", sink.readings)
	}
	wb := WritebackFor(snapshot, 2)
	if wb.Seq != 2 || len(wb.Samples) != 2 {
		t.Fatalf("writeback = %+v", wb)
	}
	if provider := sampler.Provider(); provider.OpenedCount() != provider.ClosedCount() {
		t.Fatalf("opened = %d closed = %d", provider.OpenedCount(), provider.ClosedCount())
	}
}

func TestSessionProvider(t *testing.T) {
	provider := NewProvider(2)
	first, err := provider.Open("R01", 1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := provider.Open("R02", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Open("R03", 1); err == nil {
		t.Fatal("limit should be enforced")
	}
	if provider.OpenCount() != 2 {
		t.Fatalf("open = %d", provider.OpenCount())
	}
	if provider.Pending("R01") != true {
		t.Fatal("R01 should be pending")
	}
	errs := provider.Drain([]string{first.ID, second.ID})
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	if provider.OpenCount() != 0 || provider.Pending("R01") {
		t.Fatal("drain failed")
	}
	if err := provider.Close("missing"); err == nil {
		t.Fatal("missing close should fail")
	}
}

// TestBoundaryRackSurvivesPartialWriteback reproduces the field symptom: after
// sampling completes, a boundary rack's temperature still shows empty in the
// state table. The cause was writeback replacing state with a stale/partial
// sampling snapshot, clobbering the freshest reading. Writeback must keep the
// latest sample per rack, so a boundary rack missing from a later partial round
// still reports its most recent temperature.
func TestBoundaryRackSurvivesPartialWriteback(t *testing.T) {
	sink := &testEnvAlarm{readings: make(map[string]model.EnvSample)}
	sampler := NewSampler([]string{"R01", "R02", "R06"}, NewProvider(4), sink)
	full := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 25, 50, 1),
		"R02": model.NewEnvSample("R02", 24, 50, 1),
		"R06": model.NewEnvSample("R06", 27, 55, 1), // boundary rack, already over temp
	}
	if err := sampler.ApplyReadings(full, 1); err != nil {
		t.Fatal(err)
	}
	// A later round returns a stale, partial snapshot (boundary rack R06
	// missing, R01 carrying an older seq). The freshest data must win.
	stalePartial := map[string]model.EnvSample{
		"R01": model.NewEnvSample("R01", 20, 40, 0),
	}
	if err := sampler.ApplyReadings(stalePartial, 0); err != nil {
		t.Fatal(err)
	}
	snapshot := sampler.Snapshot()
	if len(snapshot) != 3 {
		t.Fatalf("snapshot lost racks after partial writeback: %+v", snapshot)
	}
	// R06 must keep its latest (hot) reading, not be erased.
	edge, ok := snapshot["R06"]
	if !ok || !edge.Collected || edge.TempC != 27 || edge.Seq != 1 {
		t.Fatalf("boundary rack R06 lost latest sample: %+v ok=%v", edge, ok)
	}
	// R01 must keep the freshest (seq 1, 25C), not be overwritten by the stale seq 0.
	r01 := snapshot["R01"]
	if r01.TempC != 25 || r01.Seq != 1 {
		t.Fatalf("R01 clobbered by stale sample: %+v", r01)
	}
	// Downstream (alarm state) must also see the merged freshest readings, so
	// the boundary rack stays present in the state table.
	if sink.readings["R06"].TempC != 27 {
		t.Fatalf("sink lost boundary rack: %+v", sink.readings)
	}
	wb := WritebackFor(snapshot, 2)
	if wb.Seq != 2 || len(wb.Samples) != 3 || wb.Samples["R06"].TempC != 27 {
		t.Fatalf("writeback not latest-wins: %+v", wb)
	}
}
