package telegram

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gjed/sembenini-bot/internal/tuotempo"
)

const bookingURL = "https://app.tuotempo.com/mop/index.php?dbName=tt_afea_san_francesco"

// BuildMessage formats a set of new slots into a Telegram HTML message.
// Slots are grouped by SearchLabel. Each slot line includes a Google Calendar link.
//
// Example output:
//
//	🏥 OrtoBot — nuovi slot disponibili!
//
//	Sembenini - Prima Visita Ginocchio:
//	  • Ven 27/03/2026 17:50-18:05 — EUR 122.00  📅
//
//	Verifica: 26/03/2026 15:04
//
//	Prenota  |  📞 +39 045 9009090
func BuildMessage(slots []tuotempo.Slot, errs []string) string {
	var sb strings.Builder

	sb.WriteString("<b>🏥 OrtoBot — nuovi slot disponibili!</b>\n\n")

	// Group slots by SearchLabel, preserving insertion order.
	grouped := map[string][]tuotempo.Slot{}
	var order []string
	seen := map[string]bool{}
	for _, sl := range slots {
		if !seen[sl.SearchLabel] {
			order = append(order, sl.SearchLabel)
			seen[sl.SearchLabel] = true
		}
		grouped[sl.SearchLabel] = append(grouped[sl.SearchLabel], sl)
	}

	for _, label := range order {
		sb.WriteString(fmt.Sprintf("<b>%s:</b>\n", escape(label)))
		for _, sl := range grouped[label] {
			calURL := googleCalendarURL(sl)
			sb.WriteString(fmt.Sprintf(
				"  • %s %s %s-%s — EUR %s\n    <a href=\"%s\">📅 Aggiungi al calendario</a>\n",
				sl.DayOfWeek,
				sl.Date,
				sl.StartTime,
				sl.EndTime,
				sl.Price,
				calURL,
			))
		}
		sb.WriteString("\n")
	}

	sb.WriteString(fmt.Sprintf("Verifica: %s\n\n", time.Now().Format("02/01/2006 15:04")))
	sb.WriteString(fmt.Sprintf("<a href=\"%s\">Prenota</a>  |  📞 +39 045 9009090", bookingURL))

	if len(errs) > 0 {
		sb.WriteString("\n\n<b>Errori:</b>\n")
		for _, e := range errs {
			sb.WriteString(fmt.Sprintf("  • %s\n", escape(e)))
		}
	}

	return sb.String()
}

// googleCalendarURL builds a Google Calendar "add event" deep link for a slot.
// Date format in slot: "DD/MM/YYYY", time: "HH:MM".
func googleCalendarURL(sl tuotempo.Slot) string {
	start := gcalDateTime(sl.Date, sl.StartTime)
	end := gcalDateTime(sl.Date, sl.EndTime)

	q := url.Values{}
	q.Set("action", "TEMPLATE")
	q.Set("text", sl.ActivityTitle)
	q.Set("dates", start+"/"+end)
	q.Set("details", sl.SearchLabel+" — EUR "+sl.Price)
	q.Set("location", sl.AreaTitle+", "+sl.Address+", Verona")

	return "https://calendar.google.com/calendar/render?" + q.Encode()
}

// gcalDateTime converts "DD/MM/YYYY" + "HH:MM" to Google Calendar's "20060102T150405" format.
func gcalDateTime(date, t string) string {
	parsed, err := time.Parse("02/01/2006 15:04", date+" "+t)
	if err != nil {
		return ""
	}
	return parsed.Format("20060102T150405")
}

// escape escapes characters significant in Telegram HTML mode.
func escape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
