package model

type ACUnit struct {
	ID        string
	RackID    string
	Name      string
	SetPointC float64
	Mode      string
	State     string
	SwitchSeq uint64
	Healthy   bool
	LastTempC float64
}

func NewACUnit(id string, rackID string, name string, setPointC float64) ACUnit {
	return ACUnit{ID: id, RackID: rackID, Name: name, SetPointC: setPointC, Mode: UnitModeAuto, State: UnitStateNormal, Healthy: true}
}

func (u ACUnit) WithState(state string, seq uint64) ACUnit {
	u.State = state
	u.SwitchSeq = seq
	return u
}

func (u ACUnit) WithMode(mode string, seq uint64) ACUnit {
	u.Mode = mode
	u.SwitchSeq = seq
	return u
}

func (u ACUnit) WithTemp(tempC float64, seq uint64) ACUnit {
	u.LastTempC = tempC
	u.SwitchSeq = seq
	return u
}

func (u ACUnit) OnBackup() bool {
	return u.Mode == UnitModeBackup
}
