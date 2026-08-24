package alarm

import (
	"fmt"
	"sort"

	"idcpowercooling/internal/model"
)

type EnvReader interface {
	Read(rackID string) (*model.EnvSample, bool)
}

type DeviceReader interface {
	State(deviceID string) (model.Device, error)
}

func AlarmKey(kind string, rackID string, deviceID string) string {
	if deviceID != "" {
		return deviceID + ":" + kind
	}
	return rackID + ":" + kind
}

func AlarmID(kind string, rackID string, deviceID string, seq uint64) string {
	return fmt.Sprintf("%s-%s-%s-%d", kind, rackID, deviceID, seq)
}

func TempLevel(tempC float64, threshold float64) string {
	switch {
	case tempC > threshold+4:
		return model.AlarmLevelCritical
	case tempC > threshold:
		return model.AlarmLevelWarning
	default:
		return ""
	}
}

func ShouldAlarm(sample model.EnvSample, threshold float64) bool {
	return sample.Collected && sample.TempC > threshold
}

func RackIDsNeedingAlarm(samples map[string]model.EnvSample, threshold float64) []string {
	racks := make([]string, 0)
	for rackID, sample := range samples {
		if ShouldAlarm(sample, threshold) {
			racks = append(racks, rackID)
		}
	}
	sort.Strings(racks)
	return racks
}
