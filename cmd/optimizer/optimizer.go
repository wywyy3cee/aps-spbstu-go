package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"aps/apg-go/internal/sim"
)

type OptimizationParams struct {
	MinSources    int
	MaxSources    int
	MinDevices    int
	MaxDevices    int
	MinBufferSize int
	MaxBufferSize int

	MinServiceTimeMin float64
	MaxServiceTimeMin float64
	MinServiceTimeMax float64
	MaxServiceTimeMax float64

	MinLambda    float64
	MaxLambda    float64
	RequestCount int
	TotalTime    float64

	MaxAllowedRefusal float64
	StrictRefusal     bool
	MaxAvgTime        float64
	MinDesiredUtil    float64

	WRefusal         float64 // вес отказа (высокий -> более важно, чтобы отказ был низким)
	WUtil            float64 // коэффициент использования (высокий -> более важно обеспечить высокий уровень использования)
	WTime            float64 // вес по времени (высокий -> более важно иметь низкое среднее время работы в системе)
	MaxAllowedUtil   float64
	StrictThresholds bool // // если true - используем MaxAllowedRefusal, MaxAllowedUtil, MaxAvgTime
}

type OptimizationResult struct {
	Config           sim.SimulationConfig
	Result           sim.SimulationResult
	Score            float64
	AvgUtilization   float64
	AvgRefusal       float64
	TotalRefusalRate float64
}

func evaluateConfiguration(cfg sim.SimulationConfig, params OptimizationParams) OptimizationResult {
	result := sim.RunSimulation(cfg)

	avgUtil := 0.0
	for _, dev := range result.Devices {
		avgUtil += dev.Utilization
	}
	avgUtil /= float64(len(result.Devices))

	totalGenerated := 0
	totalRefused := 0
	avgRefusal := 0.0
	for _, src := range result.Sources {
		totalGenerated += src.Generated
		totalRefused += src.Refused
		avgRefusal += src.RefuseProbability
	}
	avgRefusal /= float64(len(result.Sources))
	totalRefusalRate := float64(totalRefused) / float64(totalGenerated)

	avgTotalTime := 0.0
	totalCompleted := 0
	for _, src := range result.Sources {
		completed := src.Generated - src.Refused
		if completed > 0 {
			avgTotalTime += src.AvgTotalTime * float64(completed)
			totalCompleted += completed
		}
	}
	if totalCompleted > 0 {
		avgTotalTime /= float64(totalCompleted)
	}

	// рассчитываем суммарный балл с учетом весов пользователя и поставленных ограничений и
	// нормализуем индивидуальные показатели до диапазона [0,1], где 1 является идеальным значением
	normRefusal := 1.0
	if params.MaxAllowedRefusal > 0 {
		normRefusal = 1.0 - math.Min(totalRefusalRate/params.MaxAllowedRefusal, 1.0)
	} else {
		// порог не установлен -> считаем, что конфигурация с низким уровнем отказов является хорошей
		normRefusal = 1.0 - math.Min(totalRefusalRate/0.1, 1.0)
	}

	normUtil := math.Min(avgUtil, 1.0)
	denom := cfg.ServiceTimeMax * 2
	if params.MaxAvgTime > 0 {
		denom = params.MaxAvgTime
	}
	normTime := 1.0 - math.Min(avgTotalTime/denom, 1.0)

	if params.StrictThresholds {
		if params.MaxAllowedRefusal > 0 && totalRefusalRate > params.MaxAllowedRefusal {
			return OptimizationResult{
				Config:           cfg,
				Result:           result,
				Score:            -1e6,
				AvgUtilization:   avgUtil,
				AvgRefusal:       avgRefusal,
				TotalRefusalRate: totalRefusalRate,
			}
		}

		if params.MinDesiredUtil > 0 && avgUtil < params.MinDesiredUtil {
			return OptimizationResult{
				Config:           cfg,
				Result:           result,
				Score:            -1e6,
				AvgUtilization:   avgUtil,
				AvgRefusal:       avgRefusal,
				TotalRefusalRate: totalRefusalRate,
			}
		}

		// поиск решения в заданном интервале интервале
		timeToleranceSec := 1.5 // сек
		if params.MaxAvgTime > 0 && avgTotalTime > params.MaxAvgTime+timeToleranceSec {
			return OptimizationResult{
				Config:           cfg,
				Result:           result,
				Score:            -1e6,
				AvgUtilization:   avgUtil,
				AvgRefusal:       avgRefusal,
				TotalRefusalRate: totalRefusalRate,
			}
		}
	}

	wRef := params.WRefusal
	wUtil := params.WUtil
	wTime := params.WTime
	if wRef+wUtil+wTime == 0 {
		wRef = 1.0
		wUtil = 1.0
		wTime = 1.0
	}

	// нормализуем в [0, +inf]
	score := (wRef*normRefusal + wUtil*normUtil + wTime*normTime) / (wRef + wUtil + wTime)

	return OptimizationResult{
		Config:           cfg,
		Result:           result,
		Score:            score,
		AvgUtilization:   avgUtil,
		AvgRefusal:       avgRefusal,
		TotalRefusalRate: totalRefusalRate,
	}
}

func findOptimalConfiguration(params OptimizationParams) (OptimizationResult, int) {
	var bestResult OptimizationResult
	bestResult.Score = -999999

	numSources := params.MaxSources - params.MinSources + 1
	numDevices := params.MaxDevices - params.MinDevices + 1
	numBuffers := params.MaxBufferSize - params.MinBufferSize + 1
	serviceTimeSteps := 5
	lambdaSteps := 5

	totalConfigs := numSources * numDevices * numBuffers * serviceTimeSteps * serviceTimeSteps * lambdaSteps

	configs := make(chan sim.SimulationConfig, 100)
	results := make(chan OptimizationResult, 100)

	// worker pool для горутин
	var wg sync.WaitGroup
	numWorkers := 12
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for cfg := range configs {
				results <- evaluateConfiguration(cfg, params)
			}
		}()
	}

	var bestMutex sync.Mutex
	processedCount := 0
	startTime := time.Now()
	go func() {
		for result := range results {
			bestMutex.Lock()
			processedCount++
			if result.Score > bestResult.Score {
				bestResult = result
			}
			if processedCount%100 == 0 {
				elapsed := time.Since(startTime).Seconds()
				avgTime := elapsed / float64(processedCount)
				remainingTime := avgTime * float64(totalConfigs-processedCount)
				fmt.Printf("\r📊 Обработано: %d/%d (%.0f%%) | Прошло: %.0fs | Осталось: %.0fs",
					processedCount, totalConfigs, float64(processedCount)/float64(totalConfigs)*100, elapsed, remainingTime)
			}
			bestMutex.Unlock()
		}
		fmt.Println()
	}()

	go func() {
		for sources := params.MinSources; sources <= params.MaxSources; sources++ {
			for devices := params.MinDevices; devices <= params.MaxDevices; devices++ {
				for buffer := params.MinBufferSize; buffer <= params.MaxBufferSize; buffer++ {
					for svcMinStep := 0; svcMinStep < serviceTimeSteps; svcMinStep++ {
						svcMin := params.MinServiceTimeMin + float64(svcMinStep)*(params.MaxServiceTimeMin-params.MinServiceTimeMin)/float64(serviceTimeSteps-1)
						for svcMaxStep := 0; svcMaxStep < serviceTimeSteps; svcMaxStep++ {
							svcMax := math.Max(svcMin, params.MinServiceTimeMax+float64(svcMaxStep)*(params.MaxServiceTimeMax-params.MinServiceTimeMax)/float64(serviceTimeSteps-1))

							for lambdaStep := 0; lambdaStep < lambdaSteps; lambdaStep++ {
								lambda := params.MinLambda + float64(lambdaStep)*(params.MaxLambda-params.MinLambda)/float64(lambdaSteps-1)

								cfg := sim.SimulationConfig{
									NumSources:           sources,
									NumDevices:           devices,
									BufferSize:           buffer,
									ServiceTimeMin:       svcMin / 1000.0,
									ServiceTimeMax:       svcMax / 1000.0,
									RequestsPerSource:    params.RequestCount,
									ArrivalRatePerSource: lambda,
									TotalTime:            params.TotalTime,
								}
								configs <- cfg
							}
						}
					}
				}
			}
		}
		close(configs)
	}()

	wg.Wait()
	close(results)

	return bestResult, totalConfigs
}

func printResult(result OptimizationResult) {
	fmt.Println("\nНайдена оптимальная конфигурация:")
	fmt.Printf("Источники: %d\n", result.Config.NumSources)
	fmt.Printf("Приборы: %d\n", result.Config.NumDevices)
	fmt.Printf("Размер буфера: %d\n", result.Config.BufferSize)
	fmt.Printf("Время обслуживания: %.1f-%.1f мс\n",
		result.Config.ServiceTimeMin*1000,
		result.Config.ServiceTimeMax*1000)
	fmt.Printf("Лямбда: %.2f\n", result.Config.ArrivalRatePerSource)
	fmt.Printf("Оценка конфигурации: %.3f\n", result.Score)
	fmt.Printf("Средняя загрузка приборов: %.1f%%\n", result.AvgUtilization*100)
	fmt.Printf("Средняя вероятность отказа: %.1f%%\n", result.AvgRefusal*100)

	fmt.Println("\nРезультаты по источникам:")
	fmt.Printf("%-10s %-8s %-8s %-8s %-8s %-8s %-8s %-8s\n",
		"Источник", "Сген.", "p_отк", "Tобщ мс", "Tбуф мс", "Tобсл мс", "Dобсл", "Dбуф")
	for _, src := range result.Result.Sources {
		fmt.Printf("И%-9d %-8d %-8.3f %-8.1f %-8.1f %-8.1f %-8.3f %-8.3f\n",
			src.SourceID+1,
			src.Generated,
			src.RefuseProbability,
			src.AvgTotalTime*1000,
			src.AvgBufferTime*1000,
			src.AvgServiceTime*1000,
			src.VarServiceTime,
			src.VarBufferTime)
	}

	fmt.Println("\nЗагрузка приборов:")
	fmt.Printf("%-10s %-8s\n", "Прибор", "Загрузка")
	for _, dev := range result.Result.Devices {
		fmt.Printf("П%-9d %-8.3f\n", dev.DeviceID+1, dev.Utilization)
	}

	totalGenerated := 0
	totalRefused := 0
	totalSuccessful := 0
	for _, src := range result.Result.Sources {
		totalGenerated += src.Generated
		totalRefused += src.Refused
	}
	totalSuccessful = totalGenerated - totalRefused

	var totalAvgTime, totalServiceTime, totalBufferTime float64
	var totalSuccessfulSources int
	for _, src := range result.Result.Sources {
		if src.Generated-src.Refused > 0 {
			totalAvgTime += src.AvgTotalTime
			totalServiceTime += src.AvgServiceTime
			totalBufferTime += src.AvgBufferTime
			totalSuccessfulSources++
		}
	}
	if totalSuccessfulSources > 0 {
		totalAvgTime /= float64(totalSuccessfulSources)
		totalServiceTime /= float64(totalSuccessfulSources)
		totalBufferTime /= float64(totalSuccessfulSources)
	}

	fmt.Println("\nОбщая статистика:")
	fmt.Printf("Всего сгенерировано заявок: %d\n", totalGenerated)
	fmt.Printf("Успешно обработано: %d (%.1f%%)\n", totalSuccessful, float64(totalSuccessful)/float64(totalGenerated)*100)
	fmt.Printf("Отклонено: %d (%.1f%%)\n", totalRefused, float64(totalRefused)/float64(totalGenerated)*100)
	fmt.Printf("Среднее время пребывания в системе: %.1f мс\n", totalAvgTime*1000)
}

func main() {
	reader := bufio.NewReader(os.Stdin)

	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║     Оптимизатор конфигурации системы массового обслуживания  ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println()
	fmt.Println("Пожалуйста, укажите желаемые критерии оптимизации:")
	fmt.Println()

	var maxRefusal float64
	for {
		fmt.Print("1. Средняя вероятность отказа должна составлять не более [число] %: ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		val, err := strconv.ParseFloat(input, 64)
		if err != nil || val < 0 || val > 100 {
			fmt.Println("   ❌ Ошибка: пожалуйста, введите число от 0 до 100")
			continue
		}
		maxRefusal = val / 100
		break
	}
	fmt.Println()

	var minUtil float64
	for {
		fmt.Print("2. Средняя загрузка приборов должна быть не менее [число] %: ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		val, err := strconv.ParseFloat(input, 64)
		if err != nil || val < 0 || val > 100 {
			fmt.Println("   ❌ Ошибка: пожалуйста, введите число от 0 до 100")
			continue
		}
		minUtil = val / 100
		break
	}
	fmt.Println()

	var maxTime float64
	for {
		fmt.Print("3. Среднее время пребывания (Tпреб) в системе должно быть ограничено [число] мс: ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		val, err := strconv.ParseFloat(input, 64)
		if err != nil || val <= 0 {
			fmt.Println("   ❌ Ошибка: пожалуйста, введите положительное число")
			continue
		}
		maxTime = val / 1000
		break
	}
	fmt.Println()

	fmt.Println("─────────────────────────────────────────────────────────────")
	fmt.Printf("✓ Ваши критерии:\n")
	fmt.Printf("  • Максимальная вероятность отказа: %.1f%%\n", maxRefusal*100)
	fmt.Printf("  • Минимальная загрузка приборов: %.1f%%\n", minUtil*100)
	fmt.Printf("  • Максимальное время пребывания: %.0f мс\n", maxTime*1000)
	fmt.Println("─────────────────────────────────────────────────────────────")
	fmt.Println()

	params := OptimizationParams{
		MinSources:        10,
		MaxSources:        20,
		MinDevices:        4,
		MaxDevices:        7,
		MinBufferSize:     4,
		MaxBufferSize:     10,
		MinServiceTimeMin: 2000,  // мс
		MaxServiceTimeMin: 5000,  // мс
		MinServiceTimeMax: 5000,  // мс
		MaxServiceTimeMax: 10000, // мс
		MinLambda:         0.1,
		MaxLambda:         0.6,
		RequestCount:      500,
		TotalTime:         100000000, // мс

		MaxAllowedRefusal: maxRefusal,
		MinDesiredUtil:    minUtil,
		MaxAvgTime:        maxTime,
		StrictRefusal:     true,
		StrictThresholds:  true,
		WRefusal:          1.0,
		WUtil:             1.0,
		WTime:             1.0,
	}

	fmt.Println("⏳ Начинается поиск оптимальной конфигурации...")
	fmt.Println("   (это может занять некоторое время, т.к. проверяются все комбинации параметров)")
	fmt.Println()

	startOptimization := time.Now()
	result, testedConfigs := findOptimalConfiguration(params)
	elapsed := time.Since(startOptimization)

	if result.Score < 0 {
		fmt.Printf("\n❌ Не удалось найти подходящую конфигурацию после проверки %d вариантов\n", testedConfigs)
		fmt.Printf("   Время выполнения: %.1f сек\n", elapsed.Seconds())
		fmt.Println("   Попробуйте изменить критерии оптимизации (например, расслабить требования)")
		os.Exit(1)
	}

	fmt.Printf("\n✅ Найдена подходящая конфигурация после проверки %d вариантов\n", testedConfigs)
	fmt.Printf("   Время выполнения: %.1f сек\n", elapsed.Seconds())
	fmt.Printf("   Общая вероятность отказа: %.1f%%\n", result.TotalRefusalRate*100)
	printResult(result)
}
