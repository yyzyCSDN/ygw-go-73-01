package model

type Alarm struct {
	ID       string
	DeviceID string
	RackID   string
	Kind     string
	Level    string
	State    string
	Message  string
	Seq      uint64
}

func NewAlarm(id string, rackID string, deviceID string, kind string, level string, message string, seq uint64) Alarm {
	return Alarm{ID: id, RackID: rackID, DeviceID: deviceID, Kind: kind, Level: level, State: AlarmStateActive, Message: message, Seq: seq}
}

func (a Alarm) WithState(state string) Alarm {
	a.State = state
	return a
}

func (a Alarm) Active() bool {
	return a.State == AlarmStateActive
}

func (a Alarm) Key() string {
	if a.DeviceID != "" {
		return a.DeviceID + ":" + a.Kind
	}
	return a.RackID + ":" + a.Kind
}
