package model

type UPSUnit struct {
	ID      string
	RackID  string
	Name    string
	State   string
	LoadKW  float64
	Healthy bool
}

func NewUPSUnit(id string, rackID string, name string, loadKW float64) UPSUnit {
	return UPSUnit{ID: id, RackID: rackID, Name: name, State: PowerStateUtility, LoadKW: loadKW, Healthy: true}
}

func (u UPSUnit) WithState(state string) UPSUnit {
	u.State = state
	return u
}

func (u UPSUnit) OnBattery() bool {
	return u.State == PowerStateOnBattery
}

func (u UPSUnit) WithHealth(healthy bool) UPSUnit {
	u.Healthy = healthy
	return u
}
