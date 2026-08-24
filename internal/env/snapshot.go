package env

import "idcpowercooling/internal/model"

type Writeback struct {
	Samples map[string]model.EnvSample
	Seq     uint64
}

func LatestOnly(samples map[string]model.EnvSample) map[string]model.EnvSample {
	out := make(map[string]model.EnvSample, len(samples))
	for rackID, sample := range samples {
		if existing, ok := out[rackID]; ok && !sample.StaleThan(existing) {
			out[rackID] = sample
		} else if !ok {
			out[rackID] = sample
		}
	}
	return out
}

func MergeReadings(base map[string]model.EnvSample, incoming map[string]model.EnvSample, seq uint64) map[string]model.EnvSample {
	merged := make(map[string]model.EnvSample, len(base)+len(incoming))
	for rackID, sample := range base {
		merged[rackID] = sample
	}
	for rackID, sample := range LatestOnly(incoming) {
		existing, ok := merged[rackID]
		if !ok || !sample.StaleThan(existing) {
			merged[rackID] = sample
		}
	}
	return merged
}

func WritebackFor(samples map[string]model.EnvSample, seq uint64) Writeback {
	return Writeback{Samples: LatestOnly(samples), Seq: seq}
}
