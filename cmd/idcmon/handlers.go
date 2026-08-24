package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"idcpowercooling/internal/model"
	"idcpowercooling/internal/service"
)

type Server struct {
	svc     *service.Service
	mon     *service.Monitor
	dataDir string
	started time.Time
}

func NewServer(svc *service.Service, mon *service.Monitor, dataDir string) *Server {
	return &Server{svc: svc, mon: mon, dataDir: dataDir, started: time.Now()}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/racks", s.handleRacks)
	mux.HandleFunc("/api/racks/", s.handleRack)
	mux.HandleFunc("/api/devices", s.handleDevices)
	mux.HandleFunc("/api/devices/", s.handleDevice)
	mux.HandleFunc("/api/power/state", s.handlePowerState)
	mux.HandleFunc("/api/power/loss", s.handlePowerLoss)
	mux.HandleFunc("/api/power/restore", s.handlePowerRestore)
	mux.HandleFunc("/api/power/switch", s.handlePowerSwitch)
	mux.HandleFunc("/api/power/ups/", s.handlePowerUPS)
	mux.HandleFunc("/api/cooling/units", s.handleCoolingUnits)
	mux.HandleFunc("/api/cooling/units/", s.handleCoolingUnit)
	mux.HandleFunc("/api/cooling/backup", s.handleCoolingBackup)
	mux.HandleFunc("/api/sample", s.handleSample)
	mux.HandleFunc("/api/alarms", s.handleAlarms)
	mux.HandleFunc("/api/alarms/", s.handleAlarm)
	mux.HandleFunc("/api/recover", s.handleRecover)
	mux.HandleFunc("/api/env/", s.handleEnvRack)
	mux.HandleFunc("/api/notifications", s.handleNotifications)
	mux.HandleFunc("/api/notifications/", s.handleNotificationsClear)
	mux.HandleFunc("/api/dedup", s.handleDedup)
	mux.HandleFunc("/api/dedup/", s.handleDedupPrune)
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	content, err := os.ReadFile(filepath.Join(s.dataDir, "..", "web", "console.html"))
	if err != nil {
		content, err = os.ReadFile("web/console.html")
		if err != nil {
			http.Error(w, "console page missing", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(content)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	payload := HealthPayload(s.svc, s.dataDir)
	payload["uptime_seconds"] = int(time.Since(s.started).Seconds())
	s.writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleRacks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		racks := s.svc.RackStats()
		rows := make([]map[string]any, 0, len(racks))
		for _, rack := range racks {
			rows = append(rows, map[string]any{
				"id":          rack.ID,
				"capacity_kw": rack.CapacityKW,
				"used_kw":     rack.UsedKW,
				"free_kw":     rack.FreeKW(),
				"temp_c":      rack.TempC,
				"humidity":    rack.Humidity,
				"sampled":     rack.Sampled,
				"utilization": rack.Utilization(),
				"overloaded":  rack.Overloaded(),
				"history":     s.svc.Alarm.RackHistory(rack.ID),
			})
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"racks": rows, "rack_ids": s.svc.RackIDs()})
	case http.MethodPost:
		var body struct {
			RackID  string  `json:"rack_id"`
			PowerKW float64 `json:"power_kw"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		dev := model.NewDevice("D-"+body.RackID, body.RackID, "provisioned-"+body.RackID, body.PowerKW)
		dev.ID = "SRV-" + body.RackID
		if err := s.svc.RegisterDevice(dev); err != nil {
			s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		s.writeJSON(w, http.StatusCreated, dev)
	default:
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleRack(w http.ResponseWriter, r *http.Request) {
	rackID := strings.TrimPrefix(r.URL.Path, "/api/racks/")
	if rackID == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	kwText := r.URL.Query().Get("kw")
	kw, err := strconv.ParseFloat(kwText, 64)
	if err != nil {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "kw query parameter required"})
		return
	}
	if err := s.svc.RackCapacityChange(rackID, kw); err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	plan, err := s.svc.CapacityPlan(rackID, 1.0)
	if err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"rack_id": rackID, "capacity_kw": kw, "plan": plan})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	devices := s.svc.Device.Devices()
	rows := make([]map[string]any, 0, len(devices))
	for _, dev := range devices {
		rows = append(rows, map[string]any{
			"id":           dev.ID,
			"rack_id":      dev.RackID,
			"name":         dev.Name,
			"model":        dev.Model,
			"power_kw":     dev.PowerKW,
			"online":       dev.Online,
			"healthy":      dev.Healthy,
			"seq":          dev.Seq,
			"online_state": dev.OnlineState(),
			"history":      s.svc.Alarm.DeviceHistory(dev.ID),
		})
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"devices": rows, "moves": s.svc.DeviceMoves()})
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	deviceID := strings.TrimPrefix(r.URL.Path, "/api/devices/")
	if deviceID == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		dev, err := s.svc.Device.State(deviceID)
		if err != nil {
			s.writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		rack, _ := s.svc.Alarm.DeviceRack(deviceID)
		registryRack, _ := s.svc.Device.RackOf(deviceID)
		s.writeJSON(w, http.StatusOK, map[string]any{"device": dev, "alarm_rack": rack, "registry_rack": registryRack})
	case http.MethodPost:
		action := r.URL.Query().Get("action")
		seq := s.svc.Device.NextSeq()
		switch action {
		case "move":
			rackID := r.URL.Query().Get("rack")
			if err := s.svc.MoveDevice(deviceID, rackID, seq); err != nil {
				s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
				return
			}
			rack, _ := s.svc.Alarm.DeviceRack(deviceID)
			s.writeJSON(w, http.StatusOK, map[string]any{"device_id": deviceID, "rack": rack})
		case "recover":
			if err := s.svc.RecoverDevice(deviceID, seq); err != nil {
				s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"device_id": deviceID, "recovered": true})
		default:
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "action must be move or recover"})
		}
	default:
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handlePowerState(w http.ResponseWriter, r *http.Request) {
	state, healthy := s.svc.PowerStatus()
	s.writeJSON(w, http.StatusOK, map[string]any{
		"state":         state,
		"healthy_ups":   healthy,
		"racks_battery": s.svc.Power.RacksOnBattery(),
		"switch_seq":    s.svc.Power.SwitchSeq(),
		"backup_cover":  s.svc.Power.BackupCoverage(),
		"ups":           s.svc.UPSList(),
		"rack_ups":      s.svc.RackUPSMap(),
		"ups_states":    upsStates(s.svc.UPSList()),
	})
}

func upsStates(units []model.UPSUnit) []map[string]any {
	states := make([]map[string]any, 0, len(units))
	for _, unit := range units {
		states = append(states, map[string]any{
			"id":         unit.ID,
			"on_battery": unit.OnBattery(),
			"healthy":    unit.Healthy,
		})
	}
	return states
}

func (s *Server) handlePowerSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	seq, err := strconv.ParseUint(r.URL.Query().Get("seq"), 10, 64)
	if err != nil {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "seq query parameter required"})
		return
	}
	state := r.URL.Query().Get("state")
	units := r.URL.Query().Get("units")
	unitIDs := []string{}
	if units != "" {
		unitIDs = strings.Split(units, ",")
	}
	if state == "" || len(unitIDs) == 0 {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "state and units query parameters required"})
		return
	}
	if err := s.svc.ApplySwitchResult(seq, unitIDs, state); err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"seq": seq, "state": state, "units": unitIDs})
}

func (s *Server) handlePowerUPS(w http.ResponseWriter, r *http.Request) {
	upsID := strings.TrimPrefix(r.URL.Path, "/api/power/ups/")
	if upsID == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if r.URL.Query().Get("action") != "health" {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "action must be health"})
		return
	}
	healthy := r.URL.Query().Get("healthy") != "0"
	if err := s.svc.SetUPSHealth(upsID, healthy); err != nil {
		s.writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	unit, err := s.svc.UPSState(upsID)
	if err != nil {
		s.writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, unit)
}

func (s *Server) handlePowerLoss(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	seq := s.svc.Power.NextSeq()
	if err := s.svc.UtilityLost(seq); err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"state": s.svc.Power.State(), "seq": seq})
}

func (s *Server) handlePowerRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	seq := s.svc.Power.NextSeq()
	if err := s.svc.UtilityRestored(seq); err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"state": s.svc.Power.State(), "seq": seq})
}

func (s *Server) handleCoolingUnits(w http.ResponseWriter, r *http.Request) {
	units := s.svc.Cool.Units()
	s.writeJSON(w, http.StatusOK, map[string]any{
		"units":        units,
		"health_issue": s.svc.CoolingHealth(),
		"racks":        service.RacksForUnits(units),
		"switch_seq":   s.svc.CoolingSeq(),
		"alarm_racks":  s.svc.CoolingAlarmRacks(),
	})
}

func (s *Server) handleCoolingUnit(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/cooling/units/")
	if path == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.SplitN(path, "/", 2)
	unitID := parts[0]
	if len(parts) == 2 && parts[1] == "setpoint" {
		if r.Method != http.MethodPost {
			s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		unit, err := s.svc.UnitState(unitID)
		if err != nil {
			s.writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		if err := s.svc.SetCoolingSetPoint(unit.RackID, 21); err != nil {
			s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"unit_id": unitID, "setpoint_c": 21})
		return
	}
	if r.Method != http.MethodGet {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	unit, err := s.svc.UnitState(unitID)
	if err != nil {
		s.writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, unit)
}

func (s *Server) handleCoolingBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	seq := s.svc.NextCoolingSeq()
	units := r.URL.Query().Get("units")
	unitIDs := []string{}
	if units != "" {
		unitIDs = strings.Split(units, ",")
	}
	if len(unitIDs) == 0 {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "units query parameter required"})
		return
	}
	if err := s.svc.ActivateCoolingBackup(seq, unitIDs); err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"seq": seq, "units": unitIDs})
}

func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	seq := s.svc.Env.NextSeq()
	if err := s.svc.RunSamplingCycle(seq); err != nil {
		s.writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"seq":           seq,
		"writeback":     s.svc.SampleWriteback(seq),
		"open_sessions": s.svc.OpenSessions(),
		"monitor_seq":   s.mon.Seq(),
		"pending_racks": s.svc.PendingRacks(),
	})
}

func (s *Server) handleAlarms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"alarms":      s.svc.Alarm.AlarmList(),
		"dedup_stats": s.svc.DedupStats(),
	})
}

func (s *Server) handleAlarm(w http.ResponseWriter, r *http.Request) {
	alarmID := strings.TrimPrefix(r.URL.Path, "/api/alarms/")
	if alarmID == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	alarm, err := s.svc.Alarm.AlarmByID(alarmID)
	if err != nil {
		s.writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	if err := s.svc.Alarm.Ack(alarmID); err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, alarm)
}

func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	seq := s.svc.Alarm.NextSeq()
	if err := s.svc.RecoverAfterRestart(seq); err != nil {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"recovered": true, "seq": seq})
}

func (s *Server) handleEnvRack(w http.ResponseWriter, r *http.Request) {
	rackID := strings.TrimPrefix(r.URL.Path, "/api/env/")
	if rackID == "" {
		http.NotFound(w, r)
		return
	}
	sample, err := s.svc.Env.SampleFor(rackID)
	if err != nil {
		s.writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	s.writeJSON(w, http.StatusOK, sample)
}

func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"notifications": s.svc.Notifications(),
		"count":         s.svc.Notes.Count(),
	})
}

func (s *Server) handleNotificationsClear(w http.ResponseWriter, r *http.Request) {
	if strings.TrimPrefix(r.URL.Path, "/api/notifications/") != "clear" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	s.svc.Notes.Clear()
	s.writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
}

func (s *Server) handleDedup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"stats":      s.svc.DedupStats(),
		"size":       s.svc.DedupSize(),
		"keys":       s.svc.SortedDedupKeys(),
		"buckets":    s.svc.DedupBuckets(),
		"normalized": s.svc.NormalizedDedupKey("R01:Temp"),
	})
}

func (s *Server) handleDedupPrune(w http.ResponseWriter, r *http.Request) {
	if strings.TrimPrefix(r.URL.Path, "/api/dedup/") != "prune" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		s.writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	before, err := strconv.ParseUint(r.URL.Query().Get("before"), 10, 64)
	if err != nil {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{"error": "before query parameter required"})
		return
	}
	removed := s.svc.PruneDedup(before)
	s.writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
