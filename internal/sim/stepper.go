package sim

import (
	"container/heap"
	"fmt"
)

// ОД1 пошаговый симулятор на основе календаря

type Stepper struct {
	cfg     SimulationConfig
	now     float64
	pq      eventPQ
	devices []device
	buffer  []*request
	current []*request // прибор -> запрос

	// текущая статистика
	srcGenerated []int
	srcRefused   []int
	svcStats     []struct {
		n        int
		mean, m2 float64
	}
	bufStats []struct {
		n        int
		mean, m2 float64
	}
	totalTimeSum   []float64
	lastCompletion float64
	remaining      []int
	nextArrival    []float64
	sourceRefusals []int // отказы от каждого источника

}

type StepSnapshot struct {
	Time        float64
	Event       string
	BufferIDs   []int
	BufferSrcs  []int
	DevicesBusy []bool
	DeviceReqID []int
	DeviceEnd   []float64

	Emitted []struct { // генерируемые события для этого шага
		Time float64
		Req  string
		Name string
	}

	// статистика в реальном времени
	Success     int
	Canceled    int
	PRefuse     float64
	AvgT        float64
	DeviceLoad  float64
	NextArrival []float64
	NextReqID   []int

	SourceRefusals []int // отказы от каждого источника
}

func NewStepper(cfg SimulationConfig) *Stepper {
	st := &Stepper{cfg: cfg}
	st.pq = eventPQ{}
	heap.Init(&st.pq)

	st.devices = make([]device, cfg.NumDevices)
	st.buffer = make([]*request, 0, cfg.BufferSize)
	st.current = make([]*request, cfg.NumDevices)
	st.srcGenerated = make([]int, cfg.NumSources)
	st.srcRefused = make([]int, cfg.NumSources)

	st.svcStats = make([]struct {
		n        int
		mean, m2 float64
	}, cfg.NumSources)

	st.bufStats = make([]struct {
		n        int
		mean, m2 float64
	}, cfg.NumSources)

	st.totalTimeSum = make([]float64, cfg.NumSources)
	st.remaining = make([]int, cfg.NumSources)
	st.nextArrival = make([]float64, cfg.NumSources)
	st.sourceRefusals = make([]int, cfg.NumSources)

	for s := 0; s < cfg.NumSources; s++ {
		st.remaining[s] = cfg.RequestsPerSource
		t := expRV(cfg.ArrivalRatePerSource)
		heap.Push(&st.pq, event{time: t, kind: evArrival, data: s})
		st.nextArrival[s] = t
	}
	return st
}

func (s *Stepper) HasNext() bool { return s.pq.Len() > 0 }

func (s *Stepper) Next() StepSnapshot {
	if s.pq.Len() == 0 {
		return StepSnapshot{Time: s.now, Event: "done"}
	}

	ev := heap.Pop(&s.pq).(event)
	s.now = ev.time

	if s.cfg.TotalTime > 0 && s.now > s.cfg.TotalTime {
		if ev.kind != evServiceDone {
			return s.Next()
		}
	}
	emitted := func(t float64, req string, name string, list *[]struct {
		Time float64
		Req  string
		Name string
	}) {
		*list = append(*list, struct {
			Time float64
			Req  string
			Name string
		}{Time: t, Req: req, Name: name})
	}
	var events []struct {
		Time float64
		Req  string
		Name string
	}

	// логи для истории событий
	switch ev.kind {
	case evArrival:
		src := ev.data
		if s.remaining[src] > 0 {
			r := &request{id: s.srcGenerated[src], sourceID: src, tArrive: s.now}
			s.srcGenerated[src]++
			emitted(s.now, reqName(r), "CREATED", &events)
			assigned := false
			for d := 0; d < len(s.devices); d++ {
				if s.devices[d].busyUntil <= s.now {
					stime := uniform(s.cfg.ServiceTimeMin, s.cfg.ServiceTimeMax)
					r.tStart = s.now
					r.tEnd = s.now + stime
					s.devices[d].busySum += stime
					s.devices[d].busyUntil = r.tEnd
					s.current[d] = r
					heap.Push(&s.pq, event{time: r.tEnd, kind: evServiceDone, data: d})
					emitted(s.now, reqName(r), "PUT IN DEVICE", &events)
					assigned = true
					break
				}
			}
			if !assigned {
				if len(s.buffer) >= s.cfg.BufferSize && s.cfg.BufferSize > 0 {
					dropped := s.buffer[0]
					s.buffer = s.buffer[1:]
					s.srcRefused[dropped.sourceID]++
					s.sourceRefusals[dropped.sourceID]++
					emitted(s.now, reqName(dropped), "REFUSE", &events)
				}
				if s.cfg.BufferSize > 0 {
					s.buffer = append(s.buffer, r)
					emitted(s.now, reqName(r), "PUT IN BUFFER", &events)
				} else {
					s.srcRefused[r.sourceID]++
					s.sourceRefusals[r.sourceID]++
					emitted(s.now, reqName(r), "REFUSE", &events)
				}
			}
			s.remaining[src]--
			if s.remaining[src] > 0 {
				next := s.now + expRV(s.cfg.ArrivalRatePerSource)
				heap.Push(&s.pq, event{time: next, kind: evArrival, data: src})
				s.nextArrival[src] = next
			} else {
				s.nextArrival[src] = -1
			}
		}
		// пробуем загрузить значение с буфера на любое свободное устройство
		for d := 0; d < len(s.devices) && len(s.buffer) > 0; d++ {
			if s.devices[d].busyUntil <= s.now {
				r := s.buffer[len(s.buffer)-1]
				s.buffer = s.buffer[:len(s.buffer)-1]
				stime := uniform(s.cfg.ServiceTimeMin, s.cfg.ServiceTimeMax)
				r.tStart = s.now
				r.tEnd = s.now + stime
				s.devices[d].busySum += stime
				s.devices[d].busyUntil = r.tEnd
				s.current[d] = r
				heap.Push(&s.pq, event{time: r.tEnd, kind: evServiceDone, data: d})
				emitted(s.now, reqName(r), "OUT OF BUFFER", &events)
				emitted(s.now, reqName(r), "PUT IN DEVICE", &events)
			}
		}
	case evServiceDone:
		d := ev.data
		r := s.current[d]
		if r != nil {
			s.current[d] = nil
			s.lastCompletion = s.now
			bufTime := r.tStart - r.tArrive
			svcTime := r.tEnd - r.tStart
			s.totalTimeSum[r.sourceID] += r.tEnd - r.tArrive
			emitted(s.now, reqName(r), "OUT OF DEVICE", &events)
			// обслуживание
			ws := &s.svcStats[r.sourceID]
			ws.n++
			dv := svcTime - ws.mean
			ws.mean += dv / float64(ws.n)
			ws.m2 += dv * (svcTime - ws.mean)
			// буфер
			wb := &s.bufStats[r.sourceID]
			wb.n++
			dv = bufTime - wb.mean
			wb.mean += dv / float64(wb.n)
			wb.m2 += dv * (bufTime - wb.mean)
			// завершено, если подсчитано по данным svcStats
		}
		if len(s.buffer) > 0 {
			r2 := s.buffer[len(s.buffer)-1]
			s.buffer = s.buffer[:len(s.buffer)-1]
			stime := uniform(s.cfg.ServiceTimeMin, s.cfg.ServiceTimeMax)
			r2.tStart = s.now
			r2.tEnd = s.now + stime
			s.devices[d].busySum += stime
			s.devices[d].busyUntil = r2.tEnd
			s.current[d] = r2
			heap.Push(&s.pq, event{time: r2.tEnd, kind: evServiceDone, data: d})
			emitted(s.now, reqName(r2), "OUT OF BUFFER", &events)
			emitted(s.now, reqName(r2), "PUT IN DEVICE", &events)
		}
	}

	// состояние снапа
	snap := StepSnapshot{Time: s.now}
	switch ev.kind {
	case evArrival:
		snap.Event = "arrival"
	case evServiceDone:
		snap.Event = "service_done"
	default:
		snap.Event = "unknown"
	}
	for _, b := range s.buffer {
		snap.BufferIDs = append(snap.BufferIDs, b.id)
		snap.BufferSrcs = append(snap.BufferSrcs, b.sourceID)
	}
	for d := 0; d < len(s.devices); d++ {
		busy := s.devices[d].busyUntil > s.now
		snap.DevicesBusy = append(snap.DevicesBusy, busy)
		if s.current[d] != nil {
			snap.DeviceReqID = append(snap.DeviceReqID, s.current[d].id)
		} else {
			snap.DeviceReqID = append(snap.DeviceReqID, -1)
		}
		snap.DeviceEnd = append(snap.DeviceEnd, s.devices[d].busyUntil)
	}

	snap.NextArrival = make([]float64, len(s.nextArrival))
	copy(snap.NextArrival, s.nextArrival)

	snap.NextReqID = make([]int, len(s.srcGenerated))
	copy(snap.NextReqID, s.srcGenerated)

	snap.SourceRefusals = make([]int, len(s.sourceRefusals))
	copy(snap.SourceRefusals, s.sourceRefusals)

	canceled := 0
	generated := 0
	completed := 0
	totalResp := 0.0
	for i := range s.srcRefused {
		canceled += s.srcRefused[i]
	}
	for i := range s.srcGenerated {
		generated += s.srcGenerated[i]
	}
	for i := range s.svcStats {
		completed += s.svcStats[i].n
	}
	for i := range s.totalTimeSum {
		totalResp += s.totalTimeSum[i]
	}
	pref := 0.0
	if generated > 0 {
		pref = float64(canceled) / float64(generated)
	}
	avgT := 0.0
	if completed > 0 {
		avgT = totalResp / float64(completed)
	}
	load := 0.0
	if s.now > 0 {
		sumBusy := 0.0
		for _, d := range s.devices {
			sumBusy += d.busySum
		}
		load = sumBusy / (s.now * float64(len(s.devices)))
	}
	snap.Emitted = events
	snap.Success = completed
	snap.Canceled = canceled
	snap.PRefuse = pref
	snap.AvgT = avgT
	snap.DeviceLoad = load
	return snap
}

func reqName(r *request) string {
	if r == nil {
		return "-"
	}
	return fmt.Sprintf("И%d_%d", r.sourceID+1, r.id+1)
}

func (s *Stepper) Result() SimulationResult {
	totalRealization := s.lastCompletion
	res := SimulationResult{}
	res.Sources = make([]SourceStats, s.cfg.NumSources)
	res.Devices = make([]DeviceStats, s.cfg.NumDevices)

	for src := 0; src < s.cfg.NumSources; src++ {
		gen := s.srcGenerated[src]
		refused := s.srcRefused[src]
		pRef := 0.0
		if gen > 0 {
			pRef = float64(refused) / float64(gen)
		}
		varSvc := 0.0
		if s.svcStats[src].n > 1 {
			varSvc = s.svcStats[src].m2 / float64(s.svcStats[src].n-1)
		}
		varBuf := 0.0
		if s.bufStats[src].n > 1 {
			varBuf = s.bufStats[src].m2 / float64(s.bufStats[src].n-1)
		}
		avgTotal := 0.0
		if gen-refused > 0 {
			avgTotal = s.totalTimeSum[src] / float64(gen-refused)
		}
		res.Sources[src] = SourceStats{
			SourceID:          src,
			Generated:         gen,
			Refused:           refused,
			RefuseProbability: pRef,
			AvgTotalTime:      avgTotal,
			AvgBufferTime:     s.bufStats[src].mean,
			AvgServiceTime:    s.svcStats[src].mean,
			VarServiceTime:    varSvc,
			VarBufferTime:     varBuf,
		}
	}

	for d := 0; d < s.cfg.NumDevices; d++ {
		util := 0.0
		if totalRealization > 0 {
			util = s.devices[d].busySum / totalRealization
		}
		res.Devices[d] = DeviceStats{DeviceID: d, Utilization: util}
	}
	return res
}
