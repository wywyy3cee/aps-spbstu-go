package sim

import (
	"container/heap"
	"math/rand"
	"time"
)

/*
Как работает алгоритм Уэлфорда (для вычисления среднего значения и дисперсии):
Мы используем три переменные:
- n: количество наблюдений на данный момент
- mean: текущее среднее значение наблюдений
- m2: сумма квадратов отклонений от текущего среднего

При поступлении нового наблюдения x мы обновляем эти переменные следующим образом:
1. Увеличиваем n на 1.
2. Вычисляем разницу между x и текущим средним (delta = x - mean).
3. Обновляем среднее по формуле: mean += delta / n.
4. Вычисляем разницу между x и новым средним (delta2 = x - mean).
5. Обновляем m2 по формуле: m2 += delta * delta2.

В любой момент мы можем вычислить дисперсию как:
дисперсия = m2 / (n - 1) для выборочной дисперсии (если n > 1) или
дисперсия = m2 / n для генеральной дисперсии.

Ссылки:
- https://habr.com/ru/articles/333426/
- https://changyaochen.github.io/welford/
- https://en.wikipedia.org/wiki/Algorithms_for_calculating_variance#Welford's_online_algorithm
*/

func RunSimulation(cfg SimulationConfig) SimulationResult {
	if cfg.ArrivalRatePerSource <= 0 {
		cfg.ArrivalRatePerSource = 1.0
	}
	rand.Seed(time.Now().UnixNano())

	srcGenerated := make([]int, cfg.NumSources)
	srcRefused := make([]int, cfg.NumSources)

	type welford struct {
		n        int
		mean, m2 float64
	}

	svcStats := make([]welford, cfg.NumSources)
	bufStats := make([]welford, cfg.NumSources)
	totalTimeSum := make([]float64, cfg.NumSources)

	devices := make([]device, cfg.NumDevices)
	buffer := make([]*request, 0, cfg.BufferSize)

	pq := eventPQ{}
	heap.Init(&pq)

	// сохраняем счетчик оставшихся заявок и время следующего прибытия для каждого источника
	// планируем следующие прибытия
	remaining := make([]int, cfg.NumSources)
	nextArrival := make([]float64, cfg.NumSources)
	for s := 0; s < cfg.NumSources; s++ {
		remaining[s] = cfg.RequestsPerSource
		nextArrival[s] = expRV(cfg.ArrivalRatePerSource)
		heap.Push(&pq, event{time: nextArrival[s], kind: evArrival, data: s})
	}

	now := 0.0
	reqID := 0
	inSystem := 0
	lastCompletionTime := 0.0
	currentReq := make([]*request, cfg.NumDevices)

	for pq.Len() > 0 {
		ev := heap.Pop(&pq).(event)
		now = ev.time

		if cfg.TotalTime > 0 && now > cfg.TotalTime {
			if ev.kind != evServiceDone {
				continue
			}
		}

		switch ev.kind {
		case evArrival:
			s := ev.data
			if remaining[s] <= 0 {
				// больше заявок от этого источника нет
				break
			}

			r := &request{id: reqID, sourceID: s, tArrive: now}
			reqID++
			srcGenerated[s]++

			// устройство свободно -> назначить немедленно, в противном случае поместить в буфер
			if assigned := func() bool {
				for idx := 0; idx < len(devices); idx++ {
					if devices[idx].busyUntil <= now {
						st := uniform(cfg.ServiceTimeMin, cfg.ServiceTimeMax)
						r.tStart = now
						r.tEnd = now + st
						devices[idx].busySum += st
						devices[idx].busyUntil = r.tEnd
						currentReq[idx] = r
						heap.Push(&pq, event{time: r.tEnd, kind: evServiceDone, data: idx})
						inSystem++
						return true
					}
				}
				return false
			}(); !assigned {
				// размещение буфера в порядке FIFO
				if len(buffer) >= cfg.BufferSize && cfg.BufferSize > 0 {
					dropped := buffer[0]
					buffer = buffer[1:]
					srcRefused[dropped.sourceID]++
				}
				if cfg.BufferSize > 0 {
					buffer = append(buffer, r)
				} else {
					srcRefused[r.sourceID]++
				}
			}

			remaining[s]--
			if remaining[s] > 0 {
				next := now + expRV(cfg.ArrivalRatePerSource)
				heap.Push(&pq, event{time: next, kind: evArrival, data: s})
			}

			// пробуем загрузить значение с буфера на любое свободное устройство
			for idx := 0; idx < len(devices) && len(buffer) > 0; idx++ {
				if devices[idx].busyUntil <= now {
					r := buffer[len(buffer)-1]
					buffer = buffer[:len(buffer)-1]
					st := uniform(cfg.ServiceTimeMin, cfg.ServiceTimeMax)
					r.tStart = now
					r.tEnd = now + st
					devices[idx].busySum += st
					devices[idx].busyUntil = r.tEnd
					currentReq[idx] = r
					heap.Push(&pq, event{time: r.tEnd, kind: evServiceDone, data: idx})
					inSystem++
				}
			}

		case evServiceDone:
			d := ev.data
			r := currentReq[d]
			if r == nil {
				continue
			}
			currentReq[d] = nil
			lastCompletionTime = now
			inSystem--
			s := r.sourceID

			bufTime := r.tStart - r.tArrive
			svcTime := r.tEnd - r.tStart
			totalTimeSum[s] += r.tEnd - r.tArrive

			ws := &svcStats[s]
			ws.n++
			delta := svcTime - ws.mean
			ws.mean += delta / float64(ws.n)
			ws.m2 += delta * (svcTime - ws.mean)

			wb := &bufStats[s]
			wb.n++
			delta = bufTime - wb.mean
			wb.mean += delta / float64(wb.n)
			wb.m2 += delta * (bufTime - wb.mean)

			if len(buffer) > 0 {
				r2 := buffer[len(buffer)-1]
				buffer = buffer[:len(buffer)-1]
				st := uniform(cfg.ServiceTimeMin, cfg.ServiceTimeMax)
				r2.tStart = now
				r2.tEnd = now + st
				devices[d].busySum += st
				devices[d].busyUntil = r2.tEnd
				currentReq[d] = r2
				heap.Push(&pq, event{time: r2.tEnd, kind: evServiceDone, data: d})
				inSystem++
			}
		}
	}

	totalRealization := lastCompletionTime
	res := SimulationResult{}
	res.Sources = make([]SourceStats, cfg.NumSources)
	res.Devices = make([]DeviceStats, cfg.NumDevices)

	for s := 0; s < cfg.NumSources; s++ {
		gen := srcGenerated[s]
		refused := srcRefused[s]
		pRef := 0.0
		if gen > 0 {
			pRef = float64(refused) / float64(gen)
		}
		varSvc := 0.0
		if svcStats[s].n > 1 {
			varSvc = svcStats[s].m2 / float64(svcStats[s].n-1)
		}
		varBuf := 0.0
		if bufStats[s].n > 1 {
			varBuf = bufStats[s].m2 / float64(bufStats[s].n-1)
		}
		avgTotal := 0.0
		if gen-refused > 0 {
			avgTotal = totalTimeSum[s] / float64(gen-refused)
		}
		res.Sources[s] = SourceStats{
			SourceID:          s,
			Generated:         gen,
			Refused:           refused,
			RefuseProbability: pRef,
			AvgTotalTime:      avgTotal,
			AvgBufferTime:     bufStats[s].mean,
			AvgServiceTime:    svcStats[s].mean,
			VarServiceTime:    varSvc,
			VarBufferTime:     varBuf,
		}
	}

	for d := 0; d < cfg.NumDevices; d++ {
		util := 0.0
		if totalRealization > 0 {
			util = devices[d].busySum / totalRealization
		}
		res.Devices[d] = DeviceStats{DeviceID: d, Utilization: util}
	}

	return res
}
