package telegram

import (
	"fmt"
	"strings"
	"time"

	"github.com/gjed/sembenini-bot/internal/tuotempo"
)

const bookingURL = "https://app.tuotempo.com/mop/index.php?dbName=tt_afea_san_francesco"

// BuildMessage formats a set of new slots into a Telegram HTML message.
// Slots are grouped by SearchLabel. Errors (from failed searches) are
// appended at the bottom if non-empty.
//
// Example output:
//
//	🏥 OrtoBot — nuovi slot disponibili!
//
//	Sembenini - Prima Visita Ginocchio:
//	  • Ven 27/03/2026 17:50-18:05 — EUR 122.00
//
//	Verifica: 26/03/2026 15:04
//
//	Prenota: https://...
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
			line := fmt.Sprintf(
				"  • %s %s %s-%s — EUR %s\n",
				sl.DayOfWeek,
				sl.Date,
				sl.StartTime,
				sl.EndTime,
				sl.Price,
			)
			sb.WriteString(line)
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

// escape escapes characters significant in Telegram HTML mode.
func escape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
