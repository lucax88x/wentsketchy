package items

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
)

const dateLastMonth = 9999 * 12

func datePopup() popupView {
	view := newPopup(dateItemName, 7) // Weekday headings and up to six weeks.
	view.keyWidth, view.valueWidth, view.align = 0, 300, "right"
	return view
}

func dateMonthIndex(date time.Time) int {
	return (date.Year()-1)*12 + int(date.Month())
}

func dateAction(action string, month int) (string, error) {
	if action == popupPageAction {
		return args.BuildCommand("date-calendar", action, strconv.Itoa(month))
	}
	return args.BuildCommand("date-calendar", action)
}

func dateMonthBatches(now time.Time, index int) (Batches, error) {
	index = min(max(index, 1), dateLastMonth)
	month := time.Date((index-1)/12+1, time.Month((index-1)%12+1), 1, 0, 0, 0, 0, now.Location())
	view := datePopup()
	batches := view.row(nil, "title", popupEntry{value: month.Format("January 2006")})
	batches = view.row(batches, "header", popupEntry{value: now.Format("Monday, 2 January 2006")})
	batches = dateGridRow(batches, "row.0", " Mon  Tue  Wed  Thu  Fri  Sat  Sun ", true)
	weeks := dateWeeks(month, now)
	for row := range 6 {
		name := "row." + strconv.Itoa(row+1)
		if row < len(weeks) {
			batches = dateGridRow(batches, name, weeks[row], strings.Contains(weeks[row], "["))
		} else {
			// Every month keeps six week rows, so the controls stay under the pointer.
			batches = dateGridRow(batches, name, "", false)
		}
	}
	for _, control := range []struct {
		name, icon, action string
		month              int
		visible            bool
	}{
		{popupPreviousControl, icons.Previous, popupPageAction, index - 1, index > 1},
		{popupNextControl, icons.Next, popupPageAction, index + 1, index < dateLastMonth},
		{popupRefreshControl, icons.Calendar, popupPageAction, 0, true},
		{popupCloseAction, icons.Close, popupCloseAction, 0, true},
	} {
		if !control.visible {
			batches = view.hide(batches, control.name)
			continue
		}
		script, err := dateAction(control.action, control.month)
		if err != nil {
			return nil, err
		}
		batches = view.control(batches, control.name, control.icon, script)
	}
	closeScript, err := dateAction(popupCloseAction, 0)
	if err != nil {
		return nil, err
	}
	return view.open(batches, closeScript), nil
}

func dateGridRow(batches Batches, name, text string, emphasis bool) Batches {
	view := datePopup()
	properties := view.rowArgs(name, popupEntry{value: text})
	font := "Menlo:Regular:12.0"
	if emphasis {
		font = "Menlo:Bold:12.0"
	}
	// SketchyBar's max_chars clip measures ink bounds, excluding leading blank days.
	properties = append(properties, "label.font="+font, "label.align=left",
		"label.padding_left=24", "label.padding_right=24", "label.max_chars=0", "scroll_texts=off")
	return batch(batches, properties)
}

// dateWeeks uses calendar arithmetic rather than durations, including across DST changes.
func dateWeeks(month, today time.Time) []string {
	offset := (int(month.Weekday()) + 6) % 7 // Monday first.
	days := month.AddDate(0, 1, -1).Day()
	weeks := make([]string, (offset+days+6)/7)
	for week := range weeks {
		var text strings.Builder
		for column := range 7 {
			day := week*7 + column - offset + 1
			switch {
			case day < 1 || day > days:
				text.WriteString("     ")
			case month.Year() == today.Year() && month.Month() == today.Month() && day == today.Day():
				fmt.Fprintf(&text, "[%2d] ", day)
			default:
				fmt.Fprintf(&text, " %2d  ", day)
			}
		}
		weeks[week] = text.String()
	}
	return weeks
}
