package main

import (
	"errors"
	"os"

	"idcpowercooling/internal/model"
	"idcpowercooling/internal/service"
)

type Topology struct {
	Racks    []string
	Capacity map[string]float64
	Units    []model.ACUnit
	UPSes    []model.UPSUnit
	Devices  []model.Device
}

func BuildService(cfg Config) (*service.Service, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, err
	}
	topo := DefaultTopology()
	svc, err := service.New(service.Options{
		Racks:        topo.Racks,
		RackCapacity: topo.Capacity,
		Units:        topo.Units,
		UPSes:        topo.UPSes,
		MaxOpen:      cfg.MaxOpen,
	})
	if err != nil {
		return nil, err
	}
	for _, dev := range topo.Devices {
		if err := svc.RegisterDevice(dev); err != nil {
			return nil, err
		}
	}
	return svc, nil
}

func DefaultTopology() Topology {
	racks := []string{"R01", "R02", "R03", "R04", "R05", "R06"}
	capacity := map[string]float64{
		"R01": 10, "R02": 10, "R03": 8, "R04": 8, "R05": 6, "R06": 6,
	}
	units := []model.ACUnit{
		model.NewACUnit("AC01", "R01", "rack-a-cooler-1", 22),
		model.NewACUnit("AC02", "R01", "rack-a-cooler-2", 22),
		model.NewACUnit("AC03", "R02", "rack-b-cooler-1", 22),
		model.NewACUnit("AC04", "R02", "rack-b-cooler-2", 22),
		model.NewACUnit("AC05", "R03", "rack-c-cooler-1", 23),
		model.NewACUnit("AC06", "R03", "rack-c-cooler-2", 23),
		model.NewACUnit("AC07", "R04", "rack-d-cooler-1", 23),
		model.NewACUnit("AC08", "R04", "rack-d-cooler-2", 23),
		model.NewACUnit("AC09", "R05", "rack-e-cooler-1", 24),
		model.NewACUnit("AC10", "R06", "rack-f-cooler-1", 24),
	}
	ups := []model.UPSUnit{
		model.NewUPSUnit("UPS01", "R01", "ups-a", 3.5),
		model.NewUPSUnit("UPS02", "R02", "ups-b", 3.0),
		model.NewUPSUnit("UPS03", "R03", "ups-c", 2.5),
		model.NewUPSUnit("UPS04", "R04", "ups-d", 2.5),
		model.NewUPSUnit("UPS05", "R05", "ups-e", 2.0),
		model.NewUPSUnit("UPS06", "R06", "ups-f", 2.0),
	}
	devices := []model.Device{
		model.NewDevice("SRV01", "R01", "web-01", 2.5),
		model.NewDevice("SRV02", "R01", "web-02", 2.5),
		model.NewDevice("SRV03", "R02", "db-01", 3.0),
		model.NewDevice("SRV04", "R02", "db-02", 3.0),
		model.NewDevice("SRV05", "R03", "cache-01", 2.0),
		model.NewDevice("SRV06", "R03", "cache-02", 2.0),
		model.NewDevice("SRV07", "R04", "app-01", 2.0),
		model.NewDevice("SRV08", "R05", "batch-01", 1.5),
		model.NewDevice("SRV09", "R06", "edge-01", 1.5),
	}
	return Topology{Racks: racks, Capacity: capacity, Units: units, UPSes: ups, Devices: devices}
}

func ValidateTopology(topo Topology) error {
	if len(topo.Racks) == 0 || len(topo.Units) == 0 || len(topo.UPSes) == 0 {
		return errors.New("topology must include racks, cooling units and ups units")
	}
	return nil
}
