// sendtest manually triggers a notification to all subscribers with a fake slot.
// Use it to verify the Telegram integration end-to-end without waiting for a real slot.
//
// Usage:
//
//	go run ./cmd/sendtest/
package main

import (
	charmlog "github.com/charmbracelet/log"
	"github.com/gjed/sembenini-bot/internal/config"
	"github.com/gjed/sembenini-bot/internal/store"
	"github.com/gjed/sembenini-bot/internal/telegram"
	"github.com/gjed/sembenini-bot/internal/tuotempo"
)

func main() {
	config.LoadDotEnv(".env")
	cfg := config.Load()

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		charmlog.Fatal("open store", "err", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			charmlog.Error("close store", "err", err)
		}
	}()

	bot, err := telegram.NewBot(cfg.TelegramToken)
	if err != nil {
		charmlog.Fatal("init bot", "err", err)
	}

	subscribers, err := db.ListSubscribers()
	if err != nil {
		charmlog.Fatal("list subscribers", "err", err)
	}
	if len(subscribers) == 0 {
		charmlog.Fatal("no subscribers, send /subscribe to the bot first")
	}

	fakeSlots := []tuotempo.Slot{
		{
			SlotID:        "test-slot-id-001",
			SearchLabel:   "Sembenini - Prima Visita Ginocchio",
			Date:          "27/03/2026",
			DayOfWeek:     "Ven",
			StartTime:     "17:50",
			EndTime:       "18:05",
			ResourceName:  "SEMBENINI DR. PAOLO",
			ActivityTitle: "PRIMA VISITA ORTOPEDICA GINOCCHIO",
			Price:         "122.00",
			AreaTitle:     "Clinica San Francesco - Verona",
			Address:       "Via Santini, 8",
		},
	}

	msg := telegram.BuildMessage(fakeSlots, nil)
	telegram.SendAll(bot, subscribers, msg)
	charmlog.Info("sent", "subscribers", len(subscribers))
}
