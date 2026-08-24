package model

type Device struct {
	ID      string
	RackID  string
	Name    string
	Model   string
	PowerKW float64
	Online  bool
	Healthy bool
	Seq     uint64
}

type DeviceSnapshot struct {
	Seq     uint64
	Devices map[string]Device
}

func NewDevice(id string, rackID string, name string, powerKW float64) Device {
	return Device{ID: id, RackID: rackID, Name: name, PowerKW: powerKW, Online: true, Healthy: true}
}

func (d Device) OnlineState() string {
	if d.Online {
		return DeviceOnline
	}
	return DeviceOffline
}

func (d Device) WithOnline(online bool, seq uint64) Device {
	d.Online = online
	d.Seq = seq
	return d
}

func (d Device) WithRack(rackID string, seq uint64) Device {
	d.RackID = rackID
	d.Seq = seq
	return d
}

func (d Device) WithHealthy(healthy bool, seq uint64) Device {
	d.Healthy = healthy
	d.Seq = seq
	return d
}
