package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	charmlog "github.com/charmbracelet/log"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/muesli/termenv"

	"github.com/gjed/sembenini-bot/internal/bot"
	"github.com/gjed/sembenini-bot/internal/config"
	"github.com/gjed/sembenini-bot/internal/store"
	"github.com/gjed/sembenini-bot/internal/telegram"
	"github.com/gjed/sembenini-bot/internal/tuotempo"
)

func main() {
	config.LoadDotEnv(".env")
	cfg := config.Load()

	logger := charmlog.NewWithOptions(os.Stdout, charmlog.Options{
		Level:           charmlog.DebugLevel,
		TimeFormat:      time.DateTime,
		ReportTimestamp: true,
	})
	logger.SetColorProfile(termenv.TrueColor)
	charmlog.SetDefault(logger)

	searches, err := tuotempo.LoadSearchConfigs(cfg.SearchesFile)
	if err != nil {
		charmlog.Fatal("loading search configs", "err", err)
	}

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		charmlog.Fatal("opening subscriber store", "err", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			charmlog.Error("closing subscriber store", "err", err)
		}
	}()

	tgBot, err := telegram.NewBot(cfg.TelegramToken)
	if err != nil {
		charmlog.Fatal("init Telegram bot", "err", err)
	}

	bot.StartListener(tgBot, db)

	charmlog.Info("starting daemon", "poll_interval", cfg.PollInterval)
	run(searches, tgBot, db)

	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	for {
		select {
		case <-ticker.C:
			run(searches, tgBot, db)
		case sig := <-quit:
			charmlog.Info("shutting down", "signal", sig)
			tgBot.StopReceivingUpdates()
			return
		}
	}
}

func run(searches []tuotempo.SearchConfig, tgBot *tgbotapi.BotAPI, db *store.Store) {
	if err := db.CleanupOldSlots(7 * 24 * time.Hour); err != nil {
		charmlog.Warn("cleanup old slots", "err", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	slots, errs := tuotempo.CheckAll(ctx, searches)
	for _, e := range errs {
		charmlog.Warn("search error", "err", e)
	}

	if len(slots) == 0 {
		charmlog.Info("no slots found")
		return
	}

	newSlots, err := db.FilterNewSlots(slots)
	if err != nil {
		charmlog.Error("filter new slots", "err", err)
		return
	}
	if len(newSlots) == 0 {
		charmlog.Info("no new slots (all already seen)")
		return
	}

	for _, sl := range newSlots {
		charmlog.Info("found slot", "label", sl.SearchLabel, "date", sl.Date, "doctor", sl.ResourceName, "time", sl.StartTime)
	}

	subscribers, err := db.ListSubscribers()
	if err != nil {
		charmlog.Error("listing subscribers", "err", err)
		return
	}
	if len(subscribers) == 0 {
		charmlog.Info("no subscribers, skipping notification")
		return
	}

	charmlog.Info("sending notifications", "subscribers", len(subscribers), "slots", len(newSlots))
	msg := telegram.BuildMessage(newSlots, errs)
	telegram.SendAll(tgBot, subscribers, msg)
	charmlog.Info("notifications sent")
}
