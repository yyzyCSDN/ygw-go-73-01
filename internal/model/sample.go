package model

type EnvSample struct {
	RackID    string
	TempC     float64
	Humidity  float64
	Seq       uint64
	Collected bool
}

func NewEnvSample(rackID string, tempC float64, humidity float64, seq uint64) EnvSample {
	return EnvSample{RackID: rackID, TempC: tempC, Humidity: humidity, Seq: seq, Collected: true}
}

func (s EnvSample) HighTemp(threshold float64) bool {
	return s.Collected && s.TempC > threshold
}

func (s EnvSample) HighHumidity(threshold float64) bool {
	return s.Collected && s.Humidity > threshold
}

func (s EnvSample) StaleThan(other EnvSample) bool {
	return s.Seq < other.Seq
}
