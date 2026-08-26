package alarm

type Notification struct {
	Kind     string
	RackID   string
	DeviceID string
	Level    string
	Message  string
	Seq      uint64
}

type Notifier interface {
	Send(kind string, rackID string, deviceID string, level string, message string) error
}

type NotifyLog struct {
	entries []Notification
	limit   int
}

func NewNotifyLog(limit int) *NotifyLog {
	if limit < 1 {
		limit = 1
	}
	return &NotifyLog{limit: limit}
}

func (n *NotifyLog) Send(kind string, rackID string, deviceID string, level string, message string) error {
	entry := Notification{Kind: kind, RackID: rackID, DeviceID: deviceID, Level: level, Message: message, Seq: uint64(len(n.entries) + 1)}
	n.entries = append(n.entries, entry)
	if len(n.entries) > n.limit {
		n.entries = n.entries[len(n.entries)-n.limit:]
	}
	return nil
}

func (n *NotifyLog) Entries() []Notification {
	out := make([]Notification, len(n.entries))
	copy(out, n.entries)
	return out
}

func (n *NotifyLog) Count() int {
	return len(n.entries)
}

func (n *NotifyLog) Clear() {
	n.entries = nil
}
