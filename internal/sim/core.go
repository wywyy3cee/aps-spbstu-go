package sim

import (
	"math"
	"math/rand"
)

// внутренний запрос и типы устройств, используемых при симуляции
type request struct {
	id       int
	sourceID int
	tArrive  float64
	tStart   float64
	tEnd     float64
}

type device struct {
	busyUntil float64
	busySum   float64
}

type eventType int

const (
	evArrival eventType = iota
	evServiceDone
)

type event struct {
	time float64
	kind eventType
	data int // значение индекса варьируется в зависимости от вида
}

type eventPQ []event

func (p eventPQ) Len() int           { return len(p) }
func (p eventPQ) Less(i, j int) bool { return p[i].time < p[j].time }
func (p eventPQ) Swap(i, j int)      { p[i], p[j] = p[j], p[i] }

func (p *eventPQ) Push(x interface{}) { *p = append(*p, x.(event)) }
func (p *eventPQ) Pop() interface{} {
	old := *p
	n := len(old)
	x := old[n-1]
	*p = old[:n-1]
	return x
}

// экспоненциальное распределение случайной величины
func expRV(lambda float64) float64 {
	u := rand.Float64()
	return -math.Log(1-u) / lambda
}

func uniform(min, max float64) float64 {
	return min + rand.Float64()*(max-min)
}
