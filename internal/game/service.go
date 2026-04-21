package game

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand"
	"sort"
	"time"

	"PriceGuesser/internal/kronan"
	"PriceGuesser/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrAlreadySubmitted = errors.New("game already submitted")
var ErrGameNotConfigured = errors.New("daily game is not configured")

type Service struct {
	db               *gorm.DB
	client           *kronan.Client
	location         *time.Location
	dailyProductGoal int
}

type PlayState struct {
	GameDate      time.Time
	Products      []models.DailyGameProduct
	Attempt       models.GameAttempt
	GuessByID     map[uint]models.GameGuess
	ValidationErr string
}

type ManualProductInput struct {
	Name         string
	Brand        string
	CategoryPath string
	ImageURL     string
	PriceInfo    string
	Price        int
}

func NewService(db *gorm.DB, client *kronan.Client, location *time.Location, dailyProductGoal int) *Service {
	return &Service{
		db:               db,
		client:           client,
		location:         location,
		dailyProductGoal: dailyProductGoal,
	}
}

func (s *Service) EnsureTodayGame(ctx context.Context) (*models.DailyGame, error) {
	return s.ensureGameForDate(ctx, s.today())
}

func (s *Service) AutoSyncEnabled() bool {
	return s.client != nil && s.client.Enabled()
}

func (s *Service) Today() time.Time {
	return s.today()
}

func (s *Service) LoadGameForDate(ctx context.Context, date time.Time) (*models.DailyGame, error) {
	game, err := s.loadDailyGame(ctx, date)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return game, nil
}

func (s *Service) SaveManualGame(ctx context.Context, date time.Time, products []ManualProductInput) error {
	if len(products) != s.dailyProductGoal {
		return fmt.Errorf("expected %d products, got %d", s.dailyProductGoal, len(products))
	}

	selected := make([]models.DailyGameProduct, 0, len(products))
	for i, product := range products {
		if product.Price < 0 {
			return errors.New("price must be zero or greater")
		}

		selected = append(selected, models.DailyGameProduct{
			DisplayOrder:   i + 1,
			ProductSKU:     fmt.Sprintf("manual-%s-%d", date.Format("20060102"), i+1),
			Name:           product.Name,
			Brand:          product.Brand,
			ImageURL:       product.ImageURL,
			CategoryPath:   product.CategoryPath,
			PriceInfo:      product.PriceInfo,
			Price:          product.Price,
			EffectivePrice: product.Price,
		})
	}

	return s.replaceDailyGame(ctx, date, selected)
}

func (s *Service) EnsureSession(ctx context.Context, sessionID string) (string, bool, error) {
	if parsed, err := uuid.Parse(sessionID); err == nil {
		sessionID = parsed.String()
		return sessionID, false, s.upsertSession(ctx, sessionID)
	}

	sessionID = uuid.NewString()
	return sessionID, true, s.upsertSession(ctx, sessionID)
}

func (s *Service) CurrentPlayState(ctx context.Context, sessionID string) (PlayState, error) {
	game, err := s.ensureGameForDate(ctx, s.today())
	if err != nil {
		return PlayState{}, err
	}

	attempt, err := s.ensureAttempt(ctx, sessionID, game.ID)
	if err != nil {
		return PlayState{}, err
	}

	guesses := make(map[uint]models.GameGuess, len(attempt.Guesses))
	for _, guess := range attempt.Guesses {
		guesses[guess.DailyGameProductID] = guess
	}

	return PlayState{
		GameDate:  game.GameDate,
		Products:  game.Products,
		Attempt:   attempt,
		GuessByID: guesses,
	}, nil
}

func (s *Service) SubmitGuesses(ctx context.Context, sessionID string, guesses map[uint]int) (PlayState, error) {
	game, err := s.ensureGameForDate(ctx, s.today())
	if err != nil {
		return PlayState{}, err
	}

	var state PlayState
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var attempt models.GameAttempt
		if err := tx.Preload("Guesses").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("browser_session_id = ? AND daily_game_id = ?", sessionID, game.ID).
			First(&attempt).Error; err != nil {
			return fmt.Errorf("load attempt: %w", err)
		}

		if attempt.SubmittedAt != nil {
			return ErrAlreadySubmitted
		}

		if len(guesses) != len(game.Products) {
			return errors.New("missing guesses for one or more products")
		}

		records := make([]models.GameGuess, 0, len(game.Products))
		totalDifference := 0
		exactMatches := 0

		for _, product := range game.Products {
			guessPrice, ok := guesses[product.ID]
			if !ok {
				return fmt.Errorf("missing guess for product %d", product.ID)
			}
			if guessPrice < 0 {
				return errors.New("guesses must be zero or greater")
			}

			difference := absInt(product.EffectivePrice - guessPrice)
			isExact := difference == 0
			if isExact {
				exactMatches++
			}
			totalDifference += difference

			records = append(records, models.GameGuess{
				GameAttemptID:      attempt.ID,
				DailyGameProductID: product.ID,
				GuessPrice:         guessPrice,
				ActualPrice:        product.EffectivePrice,
				Difference:         difference,
				IsExact:            isExact,
			})
		}

		now := time.Now().UTC()
		if err := tx.Create(&records).Error; err != nil {
			return fmt.Errorf("create guesses: %w", err)
		}

		if err := tx.Model(&attempt).Updates(map[string]any{
			"submitted_at":     &now,
			"total_difference": totalDifference,
			"exact_matches":    exactMatches,
		}).Error; err != nil {
			return fmt.Errorf("update attempt: %w", err)
		}

		reloaded, err := s.loadAttempt(tx, sessionID, game.ID)
		if err != nil {
			return err
		}

		guessByID := make(map[uint]models.GameGuess, len(reloaded.Guesses))
		for _, guess := range reloaded.Guesses {
			guessByID[guess.DailyGameProductID] = guess
		}

		state = PlayState{
			GameDate:  game.GameDate,
			Products:  game.Products,
			Attempt:   reloaded,
			GuessByID: guessByID,
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, ErrAlreadySubmitted) {
			return s.CurrentPlayState(ctx, sessionID)
		}
		return PlayState{}, err
	}

	return state, nil
}

func (s *Service) ensureGameForDate(ctx context.Context, date time.Time) (*models.DailyGame, error) {
	loaded, err := s.loadDailyGame(ctx, date)
	if err == nil && len(loaded.Products) == s.dailyProductGoal {
		return loaded, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if !s.AutoSyncEnabled() {
		return nil, ErrGameNotConfigured
	}

	if err := s.syncGameForDate(ctx, date); err != nil {
		return nil, err
	}

	return s.loadDailyGame(ctx, date)
}

func (s *Service) syncGameForDate(ctx context.Context, date time.Time) error {
	if !s.AutoSyncEnabled() {
		return ErrGameNotConfigured
	}

	categories, err := s.client.ListCategories(ctx)
	if err != nil {
		return fmt.Errorf("list categories: %w", err)
	}

	slugs := leafSlugs(categories)
	if len(slugs) == 0 {
		return errors.New("no leaf categories returned by API")
	}

	rng := rand.New(rand.NewSource(seedForDate(date)))
	selected := make([]models.DailyGameProduct, 0, s.dailyProductGoal)
	seenSKUs := make(map[string]struct{}, s.dailyProductGoal)
	attempts := 0
	maxAttempts := len(slugs) * 25
	if maxAttempts < 100 {
		maxAttempts = 100
	}

	for len(selected) < s.dailyProductGoal && attempts < maxAttempts {
		attempts++
		slug := slugs[rng.Intn(len(slugs))]

		page, err := s.client.CategoryProducts(ctx, slug, 1)
		if err != nil || page.PageCount == 0 || len(page.Products) == 0 {
			continue
		}

		if page.PageCount > 1 {
			pageNumber := rng.Intn(page.PageCount) + 1
			page, err = s.client.CategoryProducts(ctx, slug, pageNumber)
			if err != nil || len(page.Products) == 0 {
				continue
			}
		}

		productStub := page.Products[rng.Intn(len(page.Products))]
		if productStub.TemporaryShortage {
			continue
		}
		if _, exists := seenSKUs[productStub.SKU]; exists {
			continue
		}

		detail, err := s.client.Product(ctx, productStub.SKU)
		if err != nil || detail.TemporaryShortage {
			continue
		}

		seenSKUs[detail.SKU] = struct{}{}
		selected = append(selected, models.DailyGameProduct{
			DisplayOrder:       len(selected) + 1,
			ProductSKU:         detail.SKU,
			Name:               detail.Name,
			Brand:              detail.Brand,
			ThumbnailURL:       detail.Thumbnail,
			ImageURL:           detail.Image,
			CategoryPath:       detail.CategoryPath,
			PriceInfo:          detail.PriceInfo,
			BaseComparisonUnit: detail.BaseComparisonUnit,
			Description:        detail.Description,
			CountryOfOrigin:    detail.CountryOfOrigin,
			Price:              detail.Price,
			DiscountedPrice:    detail.DiscountedPrice,
			DiscountPercent:    detail.DiscountPercent,
			EffectivePrice:     effectivePrice(detail.Price, detail.DiscountedPrice, detail.OnSale),
			PricePerKilo:       detail.PricePerKilo,
			ChargedByWeight:    detail.ChargedByWeight,
			OnSale:             detail.OnSale,
			TemporaryShortage:  detail.TemporaryShortage,
		})
	}

	if len(selected) != s.dailyProductGoal {
		return fmt.Errorf("only selected %d of %d daily products", len(selected), s.dailyProductGoal)
	}

	return s.replaceDailyGame(ctx, date, selected)
}

func (s *Service) loadDailyGame(ctx context.Context, date time.Time) (*models.DailyGame, error) {
	var game models.DailyGame
	if err := s.db.WithContext(ctx).
		Preload("Products", func(db *gorm.DB) *gorm.DB {
			return db.Order("display_order ASC")
		}).
		Where("game_date = ?", date).
		First(&game).Error; err != nil {
		return nil, err
	}
	return &game, nil
}

func (s *Service) ensureAttempt(ctx context.Context, sessionID string, gameID uint) (models.GameAttempt, error) {
	attempt, err := s.loadAttempt(s.db.WithContext(ctx), sessionID, gameID)
	if err == nil {
		return attempt, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.GameAttempt{}, err
	}

	record := models.GameAttempt{
		BrowserSessionID: sessionID,
		DailyGameID:      gameID,
	}
	if err := s.db.WithContext(ctx).Create(&record).Error; err != nil {
		return models.GameAttempt{}, fmt.Errorf("create attempt: %w", err)
	}

	return s.loadAttempt(s.db.WithContext(ctx), sessionID, gameID)
}

func (s *Service) loadAttempt(db *gorm.DB, sessionID string, gameID uint) (models.GameAttempt, error) {
	var attempt models.GameAttempt
	err := db.Preload("Guesses", func(db *gorm.DB) *gorm.DB {
		return db.Order("daily_game_product_id ASC")
	}).Where("browser_session_id = ? AND daily_game_id = ?", sessionID, gameID).First(&attempt).Error
	return attempt, err
}

func (s *Service) upsertSession(ctx context.Context, sessionID string) error {
	now := time.Now().UTC()
	record := models.BrowserSession{
		ID:         sessionID,
		LastSeenAt: now,
	}

	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.Assignments(map[string]any{"last_seen_at": now}),
	}).Create(&record).Error
}

func (s *Service) today() time.Time {
	now := time.Now().In(s.location)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.location)
}

func (s *Service) replaceDailyGame(ctx context.Context, date time.Time, selected []models.DailyGameProduct) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var game models.DailyGame
		err := tx.Where("game_date = ?", date).First(&game).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			game = models.DailyGame{GameDate: date}
			if err := tx.Create(&game).Error; err != nil {
				return fmt.Errorf("create daily game: %w", err)
			}
		} else if err != nil {
			return fmt.Errorf("find daily game: %w", err)
		}

		var attempts []models.GameAttempt
		if err := tx.Where("daily_game_id = ?", game.ID).Find(&attempts).Error; err != nil {
			return fmt.Errorf("find attempts: %w", err)
		}

		if len(attempts) > 0 {
			attemptIDs := make([]uint, 0, len(attempts))
			for _, attempt := range attempts {
				attemptIDs = append(attemptIDs, attempt.ID)
			}

			if err := tx.Where("game_attempt_id IN ?", attemptIDs).Delete(&models.GameGuess{}).Error; err != nil {
				return fmt.Errorf("delete guesses: %w", err)
			}

			if err := tx.Where("id IN ?", attemptIDs).Delete(&models.GameAttempt{}).Error; err != nil {
				return fmt.Errorf("delete attempts: %w", err)
			}
		}

		if err := tx.Where("daily_game_id = ?", game.ID).Delete(&models.DailyGameProduct{}).Error; err != nil {
			return fmt.Errorf("delete daily products: %w", err)
		}

		for i := range selected {
			selected[i].DailyGameID = game.ID
		}

		if err := tx.Create(&selected).Error; err != nil {
			return fmt.Errorf("create daily products: %w", err)
		}

		return nil
	})
}

func leafSlugs(categories []kronan.Category) []string {
	seen := make(map[string]struct{})
	var slugs []string

	for _, category := range categories {
		if len(category.Children) == 0 {
			if _, exists := seen[category.Slug]; !exists {
				seen[category.Slug] = struct{}{}
				slugs = append(slugs, category.Slug)
			}
			continue
		}

		for _, child := range category.Children {
			if len(child.Children) == 0 {
				if _, exists := seen[child.Slug]; !exists {
					seen[child.Slug] = struct{}{}
					slugs = append(slugs, child.Slug)
				}
				continue
			}

			for _, leaf := range child.Children {
				if _, exists := seen[leaf.Slug]; exists {
					continue
				}
				seen[leaf.Slug] = struct{}{}
				slugs = append(slugs, leaf.Slug)
			}
		}
	}

	sort.Strings(slugs)
	return slugs
}

func seedForDate(date time.Time) int64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(date.Format("2006-01-02")))
	return int64(hasher.Sum64())
}

func effectivePrice(price, discountedPrice int, onSale bool) int {
	if onSale && discountedPrice > 0 {
		return discountedPrice
	}
	return price
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
