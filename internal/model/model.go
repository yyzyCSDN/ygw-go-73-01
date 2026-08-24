package model

const (
	PowerStateUtility   = "utility"
	PowerStateOnBattery = "on-battery"
	PowerStateRestoring = "restoring"
)

const (
	UnitModeAuto   = "auto"
	UnitModeBackup = "backup"
)

const (
	UnitStateNormal   = "normal"
	UnitStateHighTemp = "high-temp"
	UnitStateDegraded = "degraded"
	UnitStateRecovery = "recovery"
)

const (
	AlarmStateActive    = "active"
	AlarmStateRecovered = "recovered"
	AlarmStateAcked     = "acked"
)

const (
	AlarmLevelInfo     = "info"
	AlarmLevelWarning  = "warning"
	AlarmLevelCritical = "critical"
)

const (
	AlarmKindTemp     = "temp"
	AlarmKindHumidity = "humidity"
	AlarmKindPower    = "power"
	AlarmKindDevice   = "device"
	AlarmKindCooling  = "cooling"
)

const (
	DeviceOnline  = "online"
	DeviceOffline = "offline"
)

const (
	HealthOK       = "ok"
	HealthDegraded = "degraded"
)
