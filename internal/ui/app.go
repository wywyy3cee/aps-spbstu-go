package ui

import (
	"fmt"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"aps/apg-go/internal/sim"
)

func Run() {
	a := app.New()
	a.Settings().SetTheme(theme.LightTheme())
	w := a.NewWindow("APS Simulator (Fyne)")
	w.Resize(fyne.NewSize(900, 600))
	buildCalData := func(snap sim.StepSnapshot, sources, devices int, totalTime float64) [][]string {
		var out [][]string
		for i := 0; i < sources; i++ {
			sourceName := fmt.Sprintf("И%d", i+1)
			timeStr := ""
			status := "1"
			if i < len(snap.NextArrival) && snap.NextArrival[i] >= 0 {
				status = "0"
				timeStr = fmt.Sprintf("%.3f", snap.NextArrival[i])
			} else {
				timeStr = "-"
			}
			requests := ""
			if i < len(snap.NextReqID) {
				requests = fmt.Sprintf("%d", snap.NextReqID[i])
			}
			refusals := "0"
			if i < len(snap.SourceRefusals) {
				refusals = fmt.Sprintf("%d", snap.SourceRefusals[i])
			}
			out = append(out, []string{sourceName, timeStr, status, requests, refusals})
		}
		for i := 0; i < devices; i++ {
			deviceName := fmt.Sprintf("П%d", i+1)
			timeStr := ""
			if i < len(snap.DeviceEnd) {
				timeStr = fmt.Sprintf("%.3f", snap.DeviceEnd[i])
			} else {
				timeStr = "-"
			}
			status := "1"
			if i < len(snap.DeviceReqID) && snap.DeviceReqID[i] >= 0 {
				status = "0"
			}
			out = append(out, []string{deviceName, timeStr, status, "", ""})
		}
		if snap.Time >= totalTime {
			out = append(out, []string{"Конец мод.", fmt.Sprintf("%.1f", totalTime), "0", "", ""})
		}
		return out
	}
	type mainRunner interface{ RunOnMain(func()) }
	runOnMain := func(fn func()) {
		if d, ok := fyne.CurrentApp().Driver().(mainRunner); ok {
			d.RunOnMain(fn)
			return
		}
		fn()
	}
	sourcesEntry := widget.NewEntry()
	sourcesEntry.SetText("4")
	devicesEntry := widget.NewEntry()
	devicesEntry.SetText("4")
	bufferEntry := widget.NewEntry()
	bufferEntry.SetText("4")
	minSvcEntry := widget.NewEntry()
	minSvcEntry.SetText("2000")
	maxSvcEntry := widget.NewEntry()
	maxSvcEntry.SetText("5000")
	reqPerSrcEntry := widget.NewEntry()
	reqPerSrcEntry.SetText("50")
	lambdaEntry := widget.NewEntry()
	lambdaEntry.SetText("1.0")

	simTimeEntry := widget.NewEntry()
	simTimeEntry.SetText("10000")
	restrictIntEntry(sourcesEntry)
	restrictIntEntry(devicesEntry)
	restrictIntEntry(bufferEntry)
	restrictIntEntry(reqPerSrcEntry)
	restrictFloatEntry(lambdaEntry)
	restrictFloatEntry(minSvcEntry)
	restrictFloatEntry(maxSvcEntry)
	restrictFloatEntry(simTimeEntry)

	// обновление входных данных
	form := widget.NewForm(
		widget.NewFormItem("Sources", sourcesEntry),
		widget.NewFormItem("Devices", devicesEntry),
		widget.NewFormItem("Buffer size", bufferEntry),
		widget.NewFormItem("Service time min (ms)", minSvcEntry),
		widget.NewFormItem("Service time max (ms)", maxSvcEntry),
		widget.NewFormItem("Requests per source", reqPerSrcEntry),
		widget.NewFormItem("Lambda (arrivals per second)", lambdaEntry),
		widget.NewFormItem("Total simulation time (ms)", simTimeEntry),
	)

	bufRows := 0
	bufferTable := widget.NewTable(
		func() (int, int) { return bufRows + 1, 4 },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {},
	)
	bufferTableScroll := container.NewVScroll(bufferTable)

	var eventsData [][]string
	eventsTable := widget.NewTable(
		func() (int, int) { return len(eventsData) + 1, 3 },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {},
	)
	eventsTableScroll := container.NewVScroll(eventsTable)

	var calendarData [][]string
	calendarTable := widget.NewTable(
		func() (int, int) { return len(calendarData) + 1, 5 },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {},
	)
	calendarTableScroll := container.NewVScroll(calendarTable)
	setOD1Sizes := func() {
		br := bufRows
		er := len(eventsData)
		cr := len(calendarData)

		type tableStyle struct {
			table     *widget.Table
			rows      int
			colWidths []float32
			rowHeight float32
		}

		styles := []tableStyle{
			{table: bufferTable, rows: br + 1, colWidths: []float32{100, 100, 100, 100}, rowHeight: 26},
			{table: eventsTable, rows: er + 1, colWidths: []float32{100, 90, 200}, rowHeight: 26},
			{table: calendarTable, rows: cr + 1, colWidths: []float32{100, 80, 80, 100, 100}, rowHeight: 26},
		}
		runOnMain(func() {
			for _, style := range styles {
				t := style.table
				rows := style.rows
				for r := 0; r < rows; r++ {
					t.SetRowHeight(r, style.rowHeight)
				}
				for i, w := range style.colWidths {
					t.SetColumnWidth(i, w)
				}
			}
		})
	}

	sourcesTable := widget.NewTable(func() (int, int) { return 1, 1 }, func() fyne.CanvasObject { return widget.NewLabel("") }, func(id widget.TableCellID, o fyne.CanvasObject) {})
	devicesTable := widget.NewTable(func() (int, int) { return 1, 1 }, func() fyne.CanvasObject { return widget.NewLabel("") }, func(id widget.TableCellID, o fyne.CanvasObject) {})

	timeLabel := widget.NewLabel("Время: 0.000")
	successLabel := widget.NewLabel("Успешно обработано: 0")
	canceledLabel := widget.NewLabel("Отменено: 0")

	statusBox := container.NewVBox(
		timeLabel,
		container.NewHBox(successLabel, widget.NewLabel(" "), canceledLabel),
	)

	// комбинированная вкладка для буфера + календаря
	bufferPane := container.NewBorder(widget.NewLabel("Буфер"), nil, nil, nil, bufferTableScroll)
	calendarPane := container.NewBorder(widget.NewLabel("Календарь событий"), nil, nil, nil, calendarTableScroll)
	hSplit := container.NewHSplit(bufferPane, calendarPane)
	hSplit.Offset = 0.5
	combinedOD1 := container.NewBorder(statusBox, nil, nil, nil, hSplit)
	tabs := container.NewAppTabs(
		container.NewTabItem("Буфер + Календарь", combinedOD1),
		container.NewTabItem("События", eventsTableScroll),
		container.NewTabItem("ОР1", container.NewHSplit(sourcesTable, devicesTable)),
	)
	var bufferEntryMap map[string]float64 = make(map[string]float64)
	var runBtn *widget.Button
	var resultBtn *widget.Button
	runBtn = widget.NewButton("Авто", func() {
		sources, _ := strconv.Atoi(sourcesEntry.Text)
		devices, _ := strconv.Atoi(devicesEntry.Text)
		bufSize, _ := strconv.Atoi(bufferEntry.Text)
		minSvcMs, _ := strconv.ParseFloat(minSvcEntry.Text, 64)
		maxSvcMs, _ := strconv.ParseFloat(maxSvcEntry.Text, 64)
		minSvc := minSvcMs / 1000
		maxSvc := maxSvcMs / 1000
		reqPerSrc, _ := strconv.Atoi(reqPerSrcEntry.Text)
		lambda, _ := strconv.ParseFloat(lambdaEntry.Text, 64)
		simTimeMs, _ := strconv.ParseFloat(simTimeEntry.Text, 64)
		simTime := simTimeMs / 1000

		// очищение текущих данных
		timeLabel.SetText("Время: 0.000")
		successLabel.SetText("Успешно обработано: 0")
		canceledLabel.SetText("Отменено: 0")
		if sources < 1 || devices < 1 || bufSize < 0 || minSvc <= 0 || maxSvc <= 0 || maxSvc < minSvc {
			dialog := widget.NewLabel("Check inputs: positive numbers, max >= min")
			w.SetContent(container.NewBorder(form, nil, nil, nil, container.NewVBox(dialog, tabs, runBtn)))
			return
		}
		cfg := sim.SimulationConfig{
			NumSources:           sources,
			NumDevices:           devices,
			BufferSize:           bufSize,
			ServiceTimeMin:       minSvc,
			ServiceTimeMax:       maxSvc,
			RequestsPerSource:    reqPerSrc,
			ArrivalRatePerSource: lambda,
			TotalTime:            simTime,
		}

		eventsData = nil
		calendarData = nil
		runOnMain(func() {
			bufRows = 0
			bufferTable.Refresh()
			calendarData = nil
			calendarTable.Refresh()
		})
		go func() {
			// 1) OR1 - автоматический режим
			res := sim.RunSimulation(cfg)
			sHeader := []string{"Источник", "Сген.", "p_отк", "Tобщ", "Tбуф", "Tобсл", "Dобсл", "Dбуф"}
			sRows := len(res.Sources) + 1
			sCols := len(sHeader)
			sourcesTable.Length = func() (int, int) { return sRows, sCols }
			sourcesTable.CreateCell = func() fyne.CanvasObject { return widget.NewLabel("") }
			sourcesTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					lbl.SetText(sHeader[id.Col])
					return
				}
				s := res.Sources[id.Row-1]
				switch id.Col {
				case 0:
					lbl.SetText(fmt.Sprintf("И%d", s.SourceID+1))
				case 1:
					lbl.SetText(fmt.Sprintf("%d", s.Generated))
				case 2:
					lbl.SetText(fmt.Sprintf("%.3f", s.RefuseProbability))
				case 3:
					lbl.SetText(fmt.Sprintf("%.3f", s.AvgTotalTime))
				case 4:
					lbl.SetText(fmt.Sprintf("%.3f", s.AvgBufferTime))
				case 5:
					lbl.SetText(fmt.Sprintf("%.3f", s.AvgServiceTime))
				case 6:
					lbl.SetText(fmt.Sprintf("%.3f", s.VarServiceTime))
				case 7:
					lbl.SetText(fmt.Sprintf("%.3f", s.VarBufferTime))
				}
			}
			// изменение размера, чтобы избежать перекрытия
			for r := 0; r < sRows; r++ {
				sourcesTable.SetRowHeight(r, 26)
			}
			for i := 0; i < sCols; i++ {
				w := float32(70)
				if i == 0 {
					w = 50
				}
				if i == 1 {
					w = 60
				}
				sourcesTable.SetColumnWidth(i, w)
			}
			sourcesTable.Refresh()

			// таблица приборов
			dHeader := []string{"Прибор", "Загрузка"}
			dRows := len(res.Devices) + 1
			dCols := len(dHeader)
			devicesTable.Length = func() (int, int) { return dRows, dCols }
			devicesTable.CreateCell = func() fyne.CanvasObject { return widget.NewLabel("") }
			devicesTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					lbl.SetText(dHeader[id.Col])
					return
				}
				d := res.Devices[id.Row-1]
				switch id.Col {
				case 0:
					lbl.SetText(fmt.Sprintf("P%d", d.DeviceID+1))
				case 1:
					lbl.SetText(fmt.Sprintf("%.3f", d.Utilization))
				}
			}
			for r := 0; r < dRows; r++ {
				devicesTable.SetRowHeight(r, 26)
			}
			for i := 0; i < dCols; i++ {
				w := float32(80)
				if i == 0 {
					w = 60
				}
				devicesTable.SetColumnWidth(i, w)
			}
			devicesTable.Refresh()
			// 2) OД1 - автоматическое воспроизведение динамического режима
			localStepper := sim.NewStepper(cfg)
			eventsData = nil
			calendarData = nil

			bufRows = bufSize
			localBufferEntryMap := make(map[string]float64)
			var lastTime float64
			for localStepper.HasNext() {
				snap := localStepper.Next()
				type bufferData struct {
					ids  []int
					srcs []int
				}
				bData := bufferData{
					ids:  append([]int{}, snap.BufferIDs...),
					srcs: append([]int{}, snap.BufferSrcs...),
				}

				// обновление времени входа
				for i := 0; i < len(bData.ids); i++ {
					reqKey := fmt.Sprintf("И%d_%d", bData.srcs[i]+1, bData.ids[i])
					if _, exists := localBufferEntryMap[reqKey]; !exists {
						localBufferEntryMap[reqKey] = snap.Time
					}
				}

				safeEventsData := make([][]string, 0, len(snap.Emitted))
				for _, e := range snap.Emitted {
					safeEventsData = append(safeEventsData, []string{fmt.Sprintf("%.3f", e.Time), e.Req, e.Name})
				}
				eventsData = append(eventsData, safeEventsData...)
				eventsTable.Length = func() (int, int) { return len(eventsData) + 1, 3 }
				eventsTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
					lbl := o.(*widget.Label)
					if id.Row == 0 {
						switch id.Col {
						case 0:
							lbl.SetText("Время")
						case 1:
							lbl.SetText("Заявка")
						case 2:
							lbl.SetText("Событие")
						}
						return
					}
					if id.Row > 0 && id.Row <= len(eventsData) {
						lbl.SetText(eventsData[id.Row-1][id.Col])
					} else {
						lbl.SetText("")
					}
				}
				runOnMain(func() { eventsTable.Refresh() })
				lastTime = snap.Time
				runOnMain(func() {
					successLabel.SetText(fmt.Sprintf("Успешно обработано: %d", snap.Success))
					canceledLabel.SetText(fmt.Sprintf("Отменено: %d", snap.Canceled))
				})
			}
			runOnMain(func() { timeLabel.SetText(fmt.Sprintf("Конечное время: %.3f", lastTime)) })
			setOD1Sizes()
		}()
	})
	// ручки для ОД1
	var stepper *sim.Stepper
	nextBtn := widget.NewButton("Шаг", func() {
		if stepper == nil {
			// создание степпера из текущего значения формы
			sources, _ := strconv.Atoi(sourcesEntry.Text)
			devices, _ := strconv.Atoi(devicesEntry.Text)
			bufSize, _ := strconv.Atoi(bufferEntry.Text)
			minSvcMs, _ := strconv.ParseFloat(minSvcEntry.Text, 64)
			maxSvcMs, _ := strconv.ParseFloat(maxSvcEntry.Text, 64)
			minSvc := minSvcMs / 1000 // sec
			maxSvc := maxSvcMs / 1000 // sec
			reqPerSrc, _ := strconv.Atoi(reqPerSrcEntry.Text)
			lambda, _ := strconv.ParseFloat(lambdaEntry.Text, 64)
			cfg := sim.SimulationConfig{NumSources: sources, NumDevices: devices, BufferSize: bufSize, ServiceTimeMin: minSvc, ServiceTimeMax: maxSvc, RequestsPerSource: reqPerSrc, ArrivalRatePerSource: lambda}
			stepper = sim.NewStepper(cfg)

			bufRows = bufSize
			eventsData = nil
			calendarData = nil
			bufferEntryMap = make(map[string]float64)
			eventsTable.Length = func() (int, int) { return 1, 3 }
			eventsTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					switch id.Col {
					case 0:
						lbl.SetText("Время")
					case 1:
						lbl.SetText("Заявка")
					case 2:
						lbl.SetText("Событие")
					}
				}
			}
			calendarTable.Length = func() (int, int) { return 1, 5 }
			calendarTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					switch id.Col {
					case 0:
						lbl.SetText("Событие")
					case 1:
						lbl.SetText("Время")
					case 2:
						lbl.SetText("Признак")
					case 3:
						lbl.SetText("Число заявок")
					case 4:
						lbl.SetText("Число отказов")
					}
				}
			}
			runOnMain(func() { eventsTable.Refresh(); calendarTable.Refresh() })
			setOD1Sizes()
		}
		if stepper.HasNext() {
			snap := stepper.Next()
			sources, _ := strconv.Atoi(sourcesEntry.Text)
			devices, _ := strconv.Atoi(devicesEntry.Text)
			simTimeMs, _ := strconv.ParseFloat(simTimeEntry.Text, 64)
			simTime := simTimeMs / 1000 // сек

			// потоко-безопасные копии
			type stepData struct {
				bufferIDs     []int
				bufferSrcs    []int
				deviceReqs    []int
				deviceEnds    []float64
				nextArrivals  []float64
				nextReqIDs    []int
				emittedEvents []struct {
					Time      float64
					Req, Name string
				}
			}
			data := stepData{
				bufferIDs:    append([]int{}, snap.BufferIDs...),
				bufferSrcs:   append([]int{}, snap.BufferSrcs...),
				deviceReqs:   append([]int{}, snap.DeviceReqID...),
				deviceEnds:   append([]float64{}, snap.DeviceEnd...),
				nextArrivals: append([]float64{}, snap.NextArrival...),
				nextReqIDs:   append([]int{}, snap.NextReqID...),
			}
			data.emittedEvents = make([]struct {
				Time      float64
				Req, Name string
			}, len(snap.Emitted))
			copy(data.emittedEvents, snap.Emitted)

			for i := 0; i < len(data.bufferIDs); i++ {
				reqKey := fmt.Sprintf("И%d_%d", data.bufferSrcs[i]+1, data.bufferIDs[i])
				if _, exists := bufferEntryMap[reqKey]; !exists {
					bufferEntryMap[reqKey] = snap.Time
				}
			}
			bufferTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					switch id.Col {
					case 0:
						lbl.SetText("Индекс")
					case 1:
						lbl.SetText("Время")
					case 2:
						lbl.SetText("Источник")
					case 3:
						lbl.SetText("Заявка")
					}
					return
				}
				row := id.Row - 1
				switch id.Col {
				case 0:
					lbl.SetText(fmt.Sprintf("%d", row+1))
				case 1:
					if row < len(data.bufferIDs) {
						reqKey := fmt.Sprintf("И%d_%d", data.bufferSrcs[row]+1, data.bufferIDs[row])
						timeVal, exists := bufferEntryMap[reqKey]
						if exists {
							lbl.SetText(fmt.Sprintf("%.3f", timeVal))
						} else {
							lbl.SetText("")
						}
					} else {
						lbl.SetText("")
					}
				case 2:
					if row < len(data.bufferSrcs) {
						lbl.SetText(fmt.Sprintf("И%d", data.bufferSrcs[row]+1))
					} else {
						lbl.SetText("")
					}
				case 3:
					if row < len(data.bufferIDs) {
						lbl.SetText(fmt.Sprintf("%d", data.bufferIDs[row]))
					} else {
						lbl.SetText("")
					}
				}
			}

			// обновление событий
			localEventsData := make([][]string, 0, len(data.emittedEvents))
			for _, e := range data.emittedEvents {
				localEventsData = append(localEventsData, []string{
					fmt.Sprintf("%.3f", e.Time),
					e.Req,
					e.Name,
				})
			}
			eventsData = append(eventsData, localEventsData...)
			eventsTable.Length = func() (int, int) { return len(eventsData) + 1, 3 }
			eventsTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					switch id.Col {
					case 0:
						lbl.SetText("Время")
					case 1:
						lbl.SetText("Заявка")
					case 2:
						lbl.SetText("Событие")
					}
					return
				}
				if id.Row > 0 && id.Row <= len(eventsData) {
					lbl.SetText(eventsData[id.Row-1][id.Col])
				} else {
					lbl.SetText("")
				}
			}
			// обновление таблицы календаря (создать вне UI, назначить в UI)
			newCal2 := buildCalData(snap, sources, devices, simTime)
			runOnMain(func() {
				calendarData = newCal2
				calendarTable.Length = func() (int, int) { return len(calendarData) + 1, 5 }
				calendarTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
					lbl := o.(*widget.Label)
					if id.Row == 0 {
						switch id.Col {
						case 0:
							lbl.SetText("Событие")
						case 1:
							lbl.SetText("Время")
						case 2:
							lbl.SetText("Признак")
						case 3:
							lbl.SetText("Число заявок")
						case 4:
							lbl.SetText("Число отказов")
						}
						return
					}
					if id.Row > 0 && id.Row <= len(calendarData) {
						lbl.SetText(calendarData[id.Row-1][id.Col])
					} else {
						lbl.SetText("")
					}
				}
			})

			runOnMain(func() { bufferTable.Refresh(); eventsTable.Refresh(); calendarTable.Refresh() })
			runOnMain(func() {
				timeLabel.SetText(fmt.Sprintf("Текущее время: %.3f", snap.Time))
				successLabel.SetText(fmt.Sprintf("Успешно обработано: %d", snap.Success))
				canceledLabel.SetText(fmt.Sprintf("Отменено: %d", snap.Canceled))
			})
			setOD1Sizes()

			// проверка завершения: истекло время ИЛИ все источники завершены, устройства бездействуют, а буфер пуст.
			finished := false
			if simTime > 0 && snap.Time >= simTime {
				finished = true
			}
			if !finished {
				allSrcDone := true
				for i := 0; i < len(snap.NextArrival); i++ {
					if snap.NextArrival[i] >= 0 {
						allSrcDone = false
						break
					}
				}
				allDevIdle := true
				for i := 0; i < len(snap.DeviceReqID); i++ {
					if snap.DeviceReqID[i] >= 0 {
						allDevIdle = false
						break
					}
				}
				bufferEmpty := len(snap.BufferIDs) == 0
				if allSrcDone && allDevIdle && bufferEmpty {
					finished = true
				}
			}
			if finished {
				res := stepper.Result()
				sHeader := []string{"Источник", "Сген.", "p_отк", "Tобщ", "Tбуф", "Tобсл", "Dобсл", "Dбуф"}
				sRows := len(res.Sources) + 1
				sCols := len(sHeader)
				sourcesTable.Length = func() (int, int) { return sRows, sCols }
				sourcesTable.CreateCell = func() fyne.CanvasObject { return widget.NewLabel("") }
				sourcesTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
					lbl := o.(*widget.Label)
					if id.Row == 0 {
						lbl.SetText(sHeader[id.Col])
						return
					}
					s := res.Sources[id.Row-1]
					switch id.Col {
					case 0:
						lbl.SetText(fmt.Sprintf("И%d", s.SourceID+1))
					case 1:
						lbl.SetText(fmt.Sprintf("%d", s.Generated))
					case 2:
						lbl.SetText(fmt.Sprintf("%.3f", s.RefuseProbability))
					case 3:
						lbl.SetText(fmt.Sprintf("%.3f", s.AvgTotalTime))
					case 4:
						lbl.SetText(fmt.Sprintf("%.3f", s.AvgBufferTime))
					case 5:
						lbl.SetText(fmt.Sprintf("%.3f", s.AvgServiceTime))
					case 6:
						lbl.SetText(fmt.Sprintf("%.3f", s.VarServiceTime))
					case 7:
						lbl.SetText(fmt.Sprintf("%.3f", s.VarBufferTime))
					}
				}
				for r := 0; r < sRows; r++ {
					sourcesTable.SetRowHeight(r, 26)
				}
				for i := 0; i < sCols; i++ {
					w := float32(70)
					if i == 0 {
						w = 50
					}
					if i == 1 {
						w = 60
					}
					sourcesTable.SetColumnWidth(i, w)
				}
				sourcesTable.Refresh()
				dHeader := []string{"Прибор", "Загрузка"}
				dRows := len(res.Devices) + 1
				dCols := len(dHeader)
				devicesTable.Length = func() (int, int) { return dRows, dCols }
				devicesTable.CreateCell = func() fyne.CanvasObject { return widget.NewLabel("") }
				devicesTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
					lbl := o.(*widget.Label)
					if id.Row == 0 {
						lbl.SetText(dHeader[id.Col])
						return
					}
					d := res.Devices[id.Row-1]
					switch id.Col {
					case 0:
						lbl.SetText(fmt.Sprintf("P%d", d.DeviceID+1))
					case 1:
						lbl.SetText(fmt.Sprintf("%.3f", d.Utilization))
					}
				}
				for r := 0; r < dRows; r++ {
					devicesTable.SetRowHeight(r, 26)
				}
				for i := 0; i < dCols; i++ {
					w := float32(80)
					if i == 0 {
						w = 60
					}
					devicesTable.SetColumnWidth(i, w)
				}
				devicesTable.Refresh()
				tabs.SelectIndex(2)
			}
		}
	})
	resetBtn := widget.NewButton("Reset OD1", func() {
		// сбросить все метки состояния
		timeLabel.SetText("Время: 0.000")
		successLabel.SetText("Успешно обработано: 0")
		canceledLabel.SetText("Отменено: 0")
		stepper = nil

		eventsData = nil
		calendarData = nil
		bufferEntryMap = make(map[string]float64)

		eventsTable.Length = func() (int, int) { return 1, 3 }
		eventsTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
			lbl := o.(*widget.Label)
			if id.Row == 0 {
				switch id.Col {
				case 0:
					lbl.SetText("Время")
				case 1:
					lbl.SetText("Заявка")
				case 2:
					lbl.SetText("Событие")
				}
			}
		}
		calendarTable.Length = func() (int, int) { return 1, 5 }
		calendarTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
			lbl := o.(*widget.Label)
			if id.Row == 0 {
				switch id.Col {
				case 0:
					lbl.SetText("Событие")
				case 1:
					lbl.SetText("Время")
				case 2:
					lbl.SetText("Признак")
				case 3:
					lbl.SetText("Число заявок")
				case 4:
					lbl.SetText("Число отказов")
				}
			}
		}
		runOnMain(func() { eventsTable.Refresh(); calendarTable.Refresh() })
		bufRows = 0
		runOnMain(func() { bufferTable.Refresh() })
	})

	resultBtn = widget.NewButton("Результат", func() {
		if stepper != nil {
			res := stepper.Result()
			sHeader := []string{"Источник", "Сген.", "p_отк", "Tобщ", "Tбуф", "Tобсл", "Dобсл", "Dбуф"}
			sRows := len(res.Sources) + 1
			sCols := len(sHeader)
			sourcesTable.Length = func() (int, int) { return sRows, sCols }
			sourcesTable.CreateCell = func() fyne.CanvasObject { return widget.NewLabel("") }
			sourcesTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					lbl.SetText(sHeader[id.Col])
					return
				}
				s := res.Sources[id.Row-1]
				switch id.Col {
				case 0:
					lbl.SetText(fmt.Sprintf("И%d", s.SourceID+1))
				case 1:
					lbl.SetText(fmt.Sprintf("%d", s.Generated))
				case 2:
					lbl.SetText(fmt.Sprintf("%.3f", s.RefuseProbability))
				case 3:
					lbl.SetText(fmt.Sprintf("%.3f", s.AvgTotalTime))
				case 4:
					lbl.SetText(fmt.Sprintf("%.3f", s.AvgBufferTime))
				case 5:
					lbl.SetText(fmt.Sprintf("%.3f", s.AvgServiceTime))
				case 6:
					lbl.SetText(fmt.Sprintf("%.3f", s.VarServiceTime))
				case 7:
					lbl.SetText(fmt.Sprintf("%.3f", s.VarBufferTime))
				}
			}
			for r := 0; r < sRows; r++ {
				sourcesTable.SetRowHeight(r, 26)
			}
			for i := 0; i < sCols; i++ {
				w := float32(70)
				if i == 0 {
					w = 50
				}
				if i == 1 {
					w = 60
				}
				sourcesTable.SetColumnWidth(i, w)
			}
			sourcesTable.Refresh()

			// таблица приборов
			dHeader := []string{"Прибор", "Загрузка"}
			dRows := len(res.Devices) + 1
			dCols := len(dHeader)
			devicesTable.Length = func() (int, int) { return dRows, dCols }
			devicesTable.CreateCell = func() fyne.CanvasObject { return widget.NewLabel("") }
			devicesTable.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
				lbl := o.(*widget.Label)
				if id.Row == 0 {
					lbl.SetText(dHeader[id.Col])
					return
				}
				d := res.Devices[id.Row-1]
				switch id.Col {
				case 0:
					lbl.SetText(fmt.Sprintf("P%d", d.DeviceID+1))
				case 1:
					lbl.SetText(fmt.Sprintf("%.3f", d.Utilization))
				}
			}
			for r := 0; r < dRows; r++ {
				devicesTable.SetRowHeight(r, 26)
			}
			for i := 0; i < dCols; i++ {
				w := float32(80)
				if i == 0 {
					w = 60
				}
				devicesTable.SetColumnWidth(i, w)
			}
			devicesTable.Refresh()
		}
		tabs.SelectIndex(2)
	})
	resultBtn.Hide()

	// переключение кнопок по вкладкам
	tabs.OnChanged = func(ti *container.TabItem) {
		idx := tabs.SelectedIndex()
		if idx == 0 {
			runBtn.Disable()
			resultBtn.Show()
		} else {
			runBtn.Enable()
			resultBtn.Hide()
		}
	}
	buttons := container.NewHBox(runBtn, nextBtn, resultBtn, resetBtn)
	content := container.NewBorder(form, buttons, nil, nil, tabs)
	w.SetContent(content)
	w.ShowAndRun()
}
