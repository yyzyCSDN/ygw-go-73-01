package main

import (
	"os"

	"idcpowercooling/internal/model"
	"idcpowercooling/internal/service"
)

func HealthStatus(svc *service.Service, dataDir string) (string, string) {
	if _, err := os.Stat(dataDir); err != nil {
		return model.HealthDegraded, "data dir unavailable"
	}
	if open := svc.OpenSessions(); open > 0 {
		return model.HealthDegraded, "sampling sessions not drained"
	}
	state, _ := svc.PowerStatus()
	if state != model.PowerStateUtility {
		return model.HealthDegraded, "power not on utility"
	}
	return model.HealthOK, "ready"
}

func HealthPayload(svc *service.Service, dataDir string) map[string]any {
	status, detail := HealthStatus(svc, dataDir)
	powerState, healthyUPS := svc.PowerStatus()
	opened, closed := svc.SessionCounts()
	return map[string]any{
		"status":              status,
		"detail":              detail,
		"power_state":         powerState,
		"healthy_ups":         healthyUPS,
		"healthy_devices":     svc.HealthyDevices(),
		"open_sessions":       svc.OpenSessions(),
		"sessions_opened":     opened,
		"sessions_closed":     closed,
		"capacity_generation": svc.Cap.Generation(),
	}
}
