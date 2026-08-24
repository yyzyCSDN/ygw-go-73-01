package cooling

import (
	"sort"

	"idcpowercooling/internal/model"
)

type RackReading struct {
	RackID string
	TempC  float64
	Seq    uint64
}

func Summarize(samples map[string]model.EnvSample) []RackReading {
	readings := make([]RackReading, 0, len(samples))
	for rackID, sample := range samples {
		if !sample.Collected {
			continue
		}
		readings = append(readings, RackReading{RackID: rackID, TempC: sample.TempC, Seq: sample.Seq})
	}
	sort.Slice(readings, func(i, j int) bool { return readings[i].RackID < readings[j].RackID })
	return readings
}

func classifyTemp(tempC float64, setPointC float64) string {
	delta := tempC - setPointC
	switch {
	case delta >= 4:
		return model.UnitStateDegraded
	case delta >= 2:
		return model.UnitStateHighTemp
	case delta <= -1:
		return model.UnitStateRecovery
	default:
		return model.UnitStateNormal
	}
}

func NeedAlarm(reading RackReading, threshold float64) bool {
	return reading.TempC > threshold
}

func RacksWithAlarm(readings []RackReading, threshold float64) []string {
	racks := make([]string, 0)
	for _, reading := range readings {
		if NeedAlarm(reading, threshold) {
			racks = append(racks, reading.RackID)
		}
	}
	sort.Strings(racks)
	return racks
}
