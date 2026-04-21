package app

import (
	"context"
	"fmt"
	"log"
	"time"

	"PriceGuesser/internal/game"

	"github.com/robfig/cron/v3"
)

func StartDailySync(gameService *game.Service, schedule string, location *time.Location) (*cron.Cron, error) {
	scheduler := cron.New(cron.WithLocation(location))
	if _, err := scheduler.AddFunc(schedule, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		if _, err := gameService.EnsureTodayGame(ctx); err != nil {
			log.Printf("daily sync failed: %v", err)
		}
	}); err != nil {
		return nil, fmt.Errorf("register cron schedule: %w", err)
	}

	scheduler.Start()
	return scheduler, nil
}
