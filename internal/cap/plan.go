package cap

type Plan struct {
	RackID      string
	RequestKW   float64
	Capacity    float64
	Used        float64
	Approved    bool
	Reason      string
	RemainingKW float64
	Overloaded  bool
}

func CanFit(capacity float64, used float64, request float64) bool {
	return request >= 0 && capacity >= 0 && used+request <= capacity
}

func Remaining(capacity float64, used float64) float64 {
	remaining := capacity - used
	if remaining < 0 {
		return 0
	}
	return remaining
}

func Overload(capacity float64, used float64) bool {
	return capacity >= 0 && used > capacity
}

func BuildPlan(m *Manager, rackID string, requestKW float64) (Plan, error) {
	used, capacity, err := m.Usage(rackID)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{
		RackID:      rackID,
		RequestKW:   requestKW,
		Capacity:    capacity,
		Used:        used,
		Approved:    CanFit(capacity, used, requestKW),
		RemainingKW: Remaining(capacity, used),
		Overloaded:  Overload(capacity, used),
	}
	if !plan.Approved {
		plan.Reason = "capacity exceeded"
	}
	return plan, nil
}
