package env

import (
	"testing"

	"idcpowercooling/internal/alarm"
	"idcpowercooling/internal/dedup"
)

func TestEmptyEnvNoNilPanic(t *testing.T) {
	alarmMgr := alarm.NewManager(dedup.NewStore(16), alarm.NewNotifyLog(8))
	sampler := NewSampler([]string{"R01"}, NewProvider(2), alarmMgr)
	alarmMgr.SetEnvReader(sampler)
	if err := alarmMgr.EvaluateRack("R01"); err != nil {
		t.Fatal(err)
	}
	if len(alarmMgr.AlarmList()) != 0 {
		t.Fatalf("no alarm expected for empty rack, got %+v", alarmMgr.AlarmList())
	}
}
