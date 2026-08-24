package model

type Rack struct {
	ID         string
	Name       string
	Zone       string
	CapacityKW float64
	UsedKW     float64
	TempC      float64
	Humidity   float64
	Sampled    bool
}

func NewRack(id string, name string, zone string, capacityKW float64) Rack {
	return Rack{ID: id, Name: name, Zone: zone, CapacityKW: capacityKW}
}

func (r Rack) FreeKW() float64 {
	free := r.CapacityKW - r.UsedKW
	if free < 0 {
		return 0
	}
	return free
}

func (r Rack) Overloaded() bool {
	return r.UsedKW > r.CapacityKW
}

func (r Rack) Utilization() float64 {
	if r.CapacityKW <= 0 {
		return 0
	}
	return r.UsedKW / r.CapacityKW
}
