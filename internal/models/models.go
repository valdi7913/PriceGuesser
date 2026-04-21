package models

import "time"

type DailyGame struct {
	ID        uint      `gorm:"primaryKey"`
	GameDate  time.Time `gorm:"type:date;uniqueIndex"`
	Products  []DailyGameProduct
	CreatedAt time.Time
	UpdatedAt time.Time
}

type DailyGameProduct struct {
	ID                 uint `gorm:"primaryKey"`
	DailyGameID        uint
	DisplayOrder       int
	ProductSKU         string
	Name               string
	Brand              string
	ThumbnailURL       string
	ImageURL           string
	CategoryPath       string
	PriceInfo          string
	BaseComparisonUnit string
	Description        string
	CountryOfOrigin    string
	Price              int
	DiscountedPrice    int
	DiscountPercent    int
	EffectivePrice     int
	PricePerKilo       *int
	ChargedByWeight    bool
	OnSale             bool
	TemporaryShortage  bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type BrowserSession struct {
	ID         string `gorm:"primaryKey;type:varchar(36)"`
	LastSeenAt time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type GameAttempt struct {
	ID               uint   `gorm:"primaryKey"`
	BrowserSessionID string `gorm:"index:idx_attempt_session_game,unique"`
	DailyGameID      uint   `gorm:"index:idx_attempt_session_game,unique"`
	SubmittedAt      *time.Time
	Score            int64
	TotalDifference  int
	ExactMatches     int
	Guesses          []GameGuess
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type GameGuess struct {
	ID                 uint `gorm:"primaryKey"`
	GameAttemptID      uint `gorm:"index:idx_guess_attempt_product,unique"`
	DailyGameProductID uint `gorm:"index:idx_guess_attempt_product,unique"`
	GuessPrice         int
	ActualPrice        int
	Difference         int
	IsExact            bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}
