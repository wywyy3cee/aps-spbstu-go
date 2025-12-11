package ui

import (
	"strconv"

	"fyne.io/fyne/v2/widget"
)

func restrictIntEntry(e *widget.Entry) {
	var lastValid string = e.Text
	e.OnChanged = func(s string) {
		if s == "" {
			lastValid = ""
			return
		}
		val, err := strconv.Atoi(s)
		if err != nil || val < 0 {
			e.SetText(lastValid)
		} else {
			lastValid = s
		}
	}
}

func restrictFloatEntry(e *widget.Entry) {
	var lastValid string = e.Text
	e.OnChanged = func(s string) {
		if s == "" {
			lastValid = ""
			return
		}
		val, err := strconv.ParseFloat(s, 64)
		if err != nil || val < 0 {
			e.SetText(lastValid)
		} else {
			lastValid = s
		}
	}
}
