package alarm

import (
	"errors"
	"testing"

	"idcpowercooling/internal/cooling"
	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/model"
)

type failNotifier struct{}

func (failNotifier) Send(kind string, rackID string, deviceID string, level string, message string) error {
	return errors.New("sink unreachable")
}

func TestAlarmErrorNotSwallowed(t *testing.T) {
	store := dedup.NewStore(16)
	m := NewManager(store, failNotifier{})
	if err := m.Notify(model.AlarmKindTemp, "R01", "", model.AlarmLevelWarning, "hot", 1); err == nil {
		t.Fatal("notify must return error when delivery fails")
	}
	cm := cooling.NewManager(m)
	_ = cm.RegisterUnit(model.NewACUnit("AC01", "R01", "a", 22))
	samples := map[string]model.EnvSample{"R01": model.NewEnvSample("R01", 28, 55, 2)}
	errs := cm.Evaluate(samples, 2)
	if len(errs) == 0 {
		t.Fatal("cooling must propagate alarm delivery failure")
	}
}
