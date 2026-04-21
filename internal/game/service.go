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
var ErrResultsNotReady = errors.New("results are not ready")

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

type ResultsState struct {
	GameDate     time.Time
	Products     []models.DailyGameProduct
	Attempt      models.GameAttempt
	GuessByID    map[uint]models.GameGuess
	Rank         int
	TotalPlayers int
	Leaderboard  []LeaderboardEntry
}

type LeaderboardState struct {
	GameDate     time.Time
	HasGame      bool
	Rank         int
	TotalPlayers int
	Leaderboard  []LeaderboardEntry
}

type LeaderboardEntry struct {
	AttemptID       uint
	Rank            int
	Score           int64
	TotalDifference int
	ExactMatches    int
	IsCurrent       bool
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

func (s *Service) SaveGuess(ctx context.Context, sessionID string, productID uint, guessPrice int) (PlayState, bool, error) {
	game, err := s.ensureGameForDate(ctx, s.today())
	if err != nil {
		return PlayState{}, false, err
	}

	var state PlayState
	var completed bool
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

		if guessPrice < 0 {
			return errors.New("guesses must be zero or greater")
		}

		expectedProduct, found := nextUnguessedProduct(game.Products, attempt.Guesses)
		if !found {
			return ErrAlreadySubmitted
		}
		if expectedProduct.ID != productID {
			return errors.New("submitted guess did not match the next expected product")
		}

		record := models.GameGuess{
			GameAttemptID:      attempt.ID,
			DailyGameProductID: productID,
			GuessPrice:         guessPrice,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "game_attempt_id"}, {Name: "daily_game_product_id"}},
			DoUpdates: clause.Assignments(map[string]any{"guess_price": guessPrice}),
		}).Create(&record).Error; err != nil {
			return fmt.Errorf("save guess: %w", err)
		}

		reloaded, err := s.loadAttempt(tx, sessionID, game.ID)
		if err != nil {
			return err
		}

		if len(reloaded.Guesses) == len(game.Products) {
			if err := s.finalizeAttempt(tx, &reloaded, game.Products); err != nil {
				return err
			}
			reloaded, err = s.loadAttempt(tx, sessionID, game.ID)
			if err != nil {
				return err
			}
			completed = true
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
			current, currentErr := s.CurrentPlayState(ctx, sessionID)
			if currentErr != nil {
				return PlayState{}, false, currentErr
			}
			return current, current.Attempt.SubmittedAt != nil, nil
		}
		return PlayState{}, false, err
	}

	return state, completed, nil
}

func (s *Service) Results(ctx context.Context, sessionID string) (ResultsState, error) {
	game, err := s.ensureGameForDate(ctx, s.today())
	if err != nil {
		return ResultsState{}, err
	}

	attempt, err := s.ensureAttempt(ctx, sessionID, game.ID)
	if err != nil {
		return ResultsState{}, err
	}
	if attempt.SubmittedAt == nil {
		return ResultsState{}, ErrResultsNotReady
	}

	if err := s.repairAttemptScores(ctx, game.ID); err != nil {
		return ResultsState{}, err
	}

	attempt, err = s.loadAttempt(s.db.WithContext(ctx), sessionID, game.ID)
	if err != nil {
		return ResultsState{}, err
	}

	guessByID := make(map[uint]models.GameGuess, len(attempt.Guesses))
	for _, guess := range attempt.Guesses {
		guessByID[guess.DailyGameProductID] = guess
	}

	totalPlayers, rank, err := s.attemptStanding(ctx, attempt)
	if err != nil {
		return ResultsState{}, err
	}

	leaderboardAttempts, err := s.leaderboardAttempts(ctx, game.ID)
	if err != nil {
		return ResultsState{}, err
	}

	entries := make([]LeaderboardEntry, 0, len(leaderboardAttempts))
	for index, leaderboardAttempt := range leaderboardAttempts {
		entries = append(entries, LeaderboardEntry{
			AttemptID:       leaderboardAttempt.ID,
			Rank:            index + 1,
			Score:           leaderboardAttempt.Score,
			TotalDifference: leaderboardAttempt.TotalDifference,
			ExactMatches:    leaderboardAttempt.ExactMatches,
			IsCurrent:       leaderboardAttempt.ID == attempt.ID,
		})
	}

	return ResultsState{
		GameDate:     game.GameDate,
		Products:     game.Products,
		Attempt:      attempt,
		GuessByID:    guessByID,
		Rank:         rank,
		TotalPlayers: totalPlayers,
		Leaderboard:  entries,
	}, nil
}

func (s *Service) Leaderboard(ctx context.Context, sessionID string) (LeaderboardState, error) {
	game, err := s.LoadGameForDate(ctx, s.today())
	if err != nil {
		return LeaderboardState{}, err
	}
	if game == nil || len(game.Products) == 0 {
		return LeaderboardState{
			GameDate: s.today(),
			HasGame:  false,
		}, nil
	}

	if err := s.repairAttemptScores(ctx, game.ID); err != nil {
		return LeaderboardState{}, err
	}

	attempt, err := s.loadAttempt(s.db.WithContext(ctx), sessionID, game.ID)
	hasSubmittedAttempt := err == nil && attempt.SubmittedAt != nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return LeaderboardState{}, err
	}

	totalPlayers := 0
	rank := 0
	if hasSubmittedAttempt {
		totalPlayers, rank, err = s.attemptStanding(ctx, attempt)
		if err != nil {
			return LeaderboardState{}, err
		}
	} else {
		var total int64
		if err := s.db.WithContext(ctx).
			Model(&models.GameAttempt{}).
			Where("daily_game_id = ? AND submitted_at IS NOT NULL", game.ID).
			Count(&total).Error; err != nil {
			return LeaderboardState{}, fmt.Errorf("count leaderboard attempts: %w", err)
		}
		totalPlayers = int(total)
	}

	leaderboardAttempts, err := s.allLeaderboardAttempts(ctx, game.ID)
	if err != nil {
		return LeaderboardState{}, err
	}

	entries := make([]LeaderboardEntry, 0, len(leaderboardAttempts))
	for index, leaderboardAttempt := range leaderboardAttempts {
		entries = append(entries, LeaderboardEntry{
			AttemptID:       leaderboardAttempt.ID,
			Rank:            index + 1,
			Score:           leaderboardAttempt.Score,
			TotalDifference: leaderboardAttempt.TotalDifference,
			ExactMatches:    leaderboardAttempt.ExactMatches,
			IsCurrent:       hasSubmittedAttempt && leaderboardAttempt.ID == attempt.ID,
		})
	}

	return LeaderboardState{
		GameDate:     game.GameDate,
		HasGame:      true,
		Rank:         rank,
		TotalPlayers: totalPlayers,
		Leaderboard:  entries,
	}, nil
}

func (s *Service) finalizeAttempt(tx *gorm.DB, attempt *models.GameAttempt, products []models.DailyGameProduct) error {
	guessByProduct := make(map[uint]models.GameGuess, len(attempt.Guesses))
	for _, guess := range attempt.Guesses {
		guessByProduct[guess.DailyGameProductID] = guess
	}

	totalDifference := 0
	score := int64(0)
	exactMatches := 0

	for _, product := range products {
		guess, ok := guessByProduct[product.ID]
		if !ok {
			return fmt.Errorf("missing guess for product %d", product.ID)
		}

		difference := absInt(product.EffectivePrice - guess.GuessPrice)
		score += squaredDifference(product.EffectivePrice, guess.GuessPrice)
		isExact := difference == 0
		if isExact {
			exactMatches++
		}
		totalDifference += difference

		if err := tx.Model(&models.GameGuess{}).
			Where("id = ?", guess.ID).
			Updates(map[string]any{
				"actual_price": product.EffectivePrice,
				"difference":   difference,
				"is_exact":     isExact,
			}).Error; err != nil {
			return fmt.Errorf("finalize guess: %w", err)
		}
	}

	now := time.Now().UTC()
	if err := tx.Model(&attempt).Updates(map[string]any{
		"score":            score,
		"submitted_at":     &now,
		"total_difference": totalDifference,
		"exact_matches":    exactMatches,
	}).Error; err != nil {
		return fmt.Errorf("update attempt: %w", err)
	}

	return nil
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

func (s *Service) attemptStanding(ctx context.Context, attempt models.GameAttempt) (int, int, error) {
	var total int64
	if err := s.db.WithContext(ctx).
		Model(&models.GameAttempt{}).
		Where("daily_game_id = ? AND submitted_at IS NOT NULL", attempt.DailyGameID).
		Count(&total).Error; err != nil {
		return 0, 0, fmt.Errorf("count attempts: %w", err)
	}

	var better int64
	if err := s.db.WithContext(ctx).
		Model(&models.GameAttempt{}).
		Where("daily_game_id = ? AND submitted_at IS NOT NULL", attempt.DailyGameID).
		Where("(score < ?) OR "+
			"(score = ? AND total_difference < ?) OR "+
			"(score = ? AND total_difference = ? AND exact_matches > ?) OR "+
			"(score = ? AND total_difference = ? AND exact_matches = ? AND submitted_at < ?) OR "+
			"(score = ? AND total_difference = ? AND exact_matches = ? AND submitted_at = ? AND id < ?)",
			attempt.Score,
			attempt.Score, attempt.TotalDifference,
			attempt.Score, attempt.TotalDifference, attempt.ExactMatches,
			attempt.Score, attempt.TotalDifference, attempt.ExactMatches, attempt.SubmittedAt,
			attempt.Score, attempt.TotalDifference, attempt.ExactMatches, attempt.SubmittedAt, attempt.ID,
		).
		Count(&better).Error; err != nil {
		return 0, 0, fmt.Errorf("count better attempts: %w", err)
	}

	return int(total), int(better) + 1, nil
}

func (s *Service) leaderboardAttempts(ctx context.Context, gameID uint) ([]models.GameAttempt, error) {
	var attempts []models.GameAttempt
	if err := s.db.WithContext(ctx).
		Where("daily_game_id = ? AND submitted_at IS NOT NULL", gameID).
		Order("score ASC").
		Order("total_difference ASC").
		Order("exact_matches DESC").
		Order("submitted_at ASC").
		Order("id ASC").
		Limit(10).
		Find(&attempts).Error; err != nil {
		return nil, fmt.Errorf("load leaderboard: %w", err)
	}

	return attempts, nil
}

func (s *Service) allLeaderboardAttempts(ctx context.Context, gameID uint) ([]models.GameAttempt, error) {
	var attempts []models.GameAttempt
	if err := s.db.WithContext(ctx).
		Where("daily_game_id = ? AND submitted_at IS NOT NULL", gameID).
		Order("score ASC").
		Order("total_difference ASC").
		Order("exact_matches DESC").
		Order("submitted_at ASC").
		Order("id ASC").
		Find(&attempts).Error; err != nil {
		return nil, fmt.Errorf("load full leaderboard: %w", err)
	}

	return attempts, nil
}

func (s *Service) repairAttemptScores(ctx context.Context, gameID uint) error {
	var attempts []models.GameAttempt
	if err := s.db.WithContext(ctx).
		Preload("Guesses").
		Where("daily_game_id = ? AND submitted_at IS NOT NULL", gameID).
		Find(&attempts).Error; err != nil {
		return fmt.Errorf("load attempts for score repair: %w", err)
	}

	for _, attempt := range attempts {
		score := attemptScore(attempt.Guesses)
		if attempt.Score == score {
			continue
		}

		if err := s.db.WithContext(ctx).
			Model(&models.GameAttempt{}).
			Where("id = ?", attempt.ID).
			Update("score", score).Error; err != nil {
			return fmt.Errorf("repair attempt score: %w", err)
		}
	}

	return nil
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

func nextUnguessedProduct(products []models.DailyGameProduct, guesses []models.GameGuess) (models.DailyGameProduct, bool) {
	guessed := make(map[uint]struct{}, len(guesses))
	for _, guess := range guesses {
		guessed[guess.DailyGameProductID] = struct{}{}
	}

	for _, product := range products {
		if _, ok := guessed[product.ID]; ok {
			continue
		}
		return product, true
	}

	return models.DailyGameProduct{}, false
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

func squaredDifference(actual int, guess int) int64 {
	delta := int64(actual - guess)
	return delta * delta
}

func attemptScore(guesses []models.GameGuess) int64 {
	score := int64(0)
	for _, guess := range guesses {
		if guess.ActualPrice != 0 || guess.GuessPrice != 0 {
			score += squaredDifference(guess.ActualPrice, guess.GuessPrice)
			continue
		}

		score += int64(guess.Difference) * int64(guess.Difference)
	}
	return score
}
