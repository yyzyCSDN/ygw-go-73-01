package env

import "testing"

func TestSampleHandleClosed(t *testing.T) {
	provider := NewProvider(3)
	sampler := NewSampler([]string{"R01", "R02", "R03"}, provider, nil)
	for seq := uint64(1); seq <= 3; seq++ {
		if _, err := sampler.Collect(seq); err != nil {
			t.Fatalf("collect %d failed: %v", seq, err)
		}
	}
	if open := provider.OpenCount(); open != 0 {
		t.Fatalf("open sessions = %d, want 0 after drain", open)
	}
	if provider.OpenedCount() != provider.ClosedCount() {
		t.Fatalf("opened %d != closed %d", provider.OpenedCount(), provider.ClosedCount())
	}
}
