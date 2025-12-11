package sim

type SimulationConfig struct {
	NumSources           int
	NumDevices           int
	BufferSize           int
	ServiceTimeMin       float64
	ServiceTimeMax       float64
	RequestsPerSource    int
	ArrivalRatePerSource float64 // время между заявками
	TotalTime            float64 // секунды
}

type SourceStats struct {
	SourceID          int
	Generated         int
	Refused           int
	RefuseProbability float64
	AvgTotalTime      float64
	AvgBufferTime     float64
	AvgServiceTime    float64
	VarServiceTime    float64
	VarBufferTime     float64
}

type DeviceStats struct {
	DeviceID    int
	Utilization float64
}

type SimulationResult struct {
	Sources []SourceStats
	Devices []DeviceStats
}
