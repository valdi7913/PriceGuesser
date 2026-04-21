package viewmodel

import (
	"strconv"
	"strings"
	"time"

	"PriceGuesser/internal/game"
	"PriceGuesser/internal/models"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var iskPrinter = message.NewPrinter(language.Icelandic)

type HomeView struct {
	GameDate        string
	HasGame         bool
	AutoSyncEnabled bool
}

type AboutView struct {
	GameDate string
}

type PlayPageView struct {
	GameDate        string
	HasGame         bool
	AutoSyncEnabled bool
	Panel           PlayPanelView
}

type PlayPanelView struct {
	GameDate       string
	AnsweredCount  int
	RemainingCount int
	TotalCount     int
	Current        PlayCardView
	ValidationErr  string
}

type ResultsPageView struct {
	GameDate string
	Panel    ResultsPanelView
}

type ResultsPanelView struct {
	GameDate        string
	TotalDifference int
	ExactMatches    int
	Rank            int
	TotalPlayers    int
	Cards           []ResultsCardView
	Leaderboard     []LeaderboardRowView
}

type PlayCardView struct {
	ID                 uint
	Order              int
	Name               string
	Brand              string
	CategoryPath       string
	ImageURL           string
	PriceInfo          string
	PricePerKilo       string
	BaseComparisonUnit string
	ChargedByWeight    bool
	OnSale             bool
	DiscountPercent    int
	GuessValue         string
}

type ResultsCardView struct {
	PlayCardView
	ActualPrice int
	Difference  int
	IsExact     bool
}

type LeaderboardRowView struct {
	Rank            int
	TotalDifference int
	ExactMatches    int
	IsCurrent       bool
}

type AdminView struct {
	TargetDate      string
	HasExistingGame bool
	AutoSyncEnabled bool
	SaveMessage     string
	ErrorMessage    string
	Products        []AdminProductView
}

type AdminProductView struct {
	Index        int
	Name         string
	Brand        string
	CategoryPath string
	ImageURL     string
	PriceInfo    string
	Price        string
}

func BuildHomeView(date time.Time, hasGame bool, autoSyncEnabled bool) HomeView {
	return HomeView{
		GameDate:        humanDate(date),
		HasGame:         hasGame,
		AutoSyncEnabled: autoSyncEnabled,
	}
}

func BuildAboutView(date time.Time) AboutView {
	return AboutView{GameDate: humanDate(date)}
}

func BuildPlayPageView(state game.PlayState) PlayPageView {
	return PlayPageView{
		GameDate: humanDate(state.GameDate),
		HasGame:  true,
		Panel:    BuildPlayPanelView(state),
	}
}

func BuildEmptyPlayPageView(date time.Time, autoSyncEnabled bool) PlayPageView {
	return PlayPageView{
		GameDate:        humanDate(date),
		HasGame:         false,
		AutoSyncEnabled: autoSyncEnabled,
	}
}

func BuildPlayPanelView(state game.PlayState) PlayPanelView {
	current, answeredCount := currentPlayCard(state.Products, state.GuessByID)

	return PlayPanelView{
		GameDate:       humanDate(state.GameDate),
		AnsweredCount:  answeredCount,
		RemainingCount: len(state.Products) - answeredCount,
		TotalCount:     len(state.Products),
		Current:        current,
		ValidationErr:  state.ValidationErr,
	}
}

func BuildResultsPageView(state game.ResultsState) ResultsPageView {
	return ResultsPageView{
		GameDate: humanDate(state.GameDate),
		Panel:    BuildResultsPanelView(state),
	}
}

func BuildResultsPanelView(state game.ResultsState) ResultsPanelView {
	cards := make([]ResultsCardView, 0, len(state.Products))
	for _, product := range state.Products {
		base := playCardFromProduct(product, state.GuessByID)
		guess := state.GuessByID[product.ID]
		cards = append(cards, ResultsCardView{
			PlayCardView: base,
			ActualPrice:  guess.ActualPrice,
			Difference:   guess.Difference,
			IsExact:      guess.IsExact,
		})
	}

	leaderboard := make([]LeaderboardRowView, 0, len(state.Leaderboard))
	for _, entry := range state.Leaderboard {
		leaderboard = append(leaderboard, LeaderboardRowView{
			Rank:            entry.Rank,
			TotalDifference: entry.TotalDifference,
			ExactMatches:    entry.ExactMatches,
			IsCurrent:       entry.IsCurrent,
		})
	}

	return ResultsPanelView{
		GameDate:        humanDate(state.GameDate),
		TotalDifference: state.Attempt.TotalDifference,
		ExactMatches:    state.Attempt.ExactMatches,
		Rank:            state.Rank,
		TotalPlayers:    state.TotalPlayers,
		Cards:           cards,
		Leaderboard:     leaderboard,
	}
}

func BuildAdminView(date time.Time, existingProducts int, autoSyncEnabled bool) AdminView {
	products := make([]AdminProductView, 0, 3)
	for i := 1; i <= 3; i++ {
		products = append(products, AdminProductView{Index: i})
	}

	return AdminView{
		TargetDate:      date.Format("2006-01-02"),
		HasExistingGame: existingProducts > 0,
		AutoSyncEnabled: autoSyncEnabled,
		Products:        products,
	}
}

func BuildAdminViewFromInputs(date time.Time, products []AdminProductView, hasExistingGame bool, autoSyncEnabled bool, saveMessage string, errorMessage string) AdminView {
	return AdminView{
		TargetDate:      date.Format("2006-01-02"),
		HasExistingGame: hasExistingGame,
		AutoSyncEnabled: autoSyncEnabled,
		SaveMessage:     saveMessage,
		ErrorMessage:    errorMessage,
		Products:        products,
	}
}

func FormatISK(value int) string {
	return iskPrinter.Sprintf("%d kr.", value)
}

func FormatDiff(value int) string {
	if value == 0 {
		return "Spot on"
	}
	return iskPrinter.Sprintf("%d kr. off", value)
}

func GuessFieldName(id uint) string {
	return "guess_" + strconv.FormatUint(uint64(id), 10)
}

func humanDate(value time.Time) string {
	return value.Format("2 January 2006")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func playCardFromProduct(product models.DailyGameProduct, guesses map[uint]models.GameGuess) PlayCardView {
	card := PlayCardView{
		ID:                 product.ID,
		Order:              product.DisplayOrder,
		Name:               product.Name,
		Brand:              product.Brand,
		CategoryPath:       product.CategoryPath,
		ImageURL:           firstNonEmpty(product.ImageURL, product.ThumbnailURL),
		PriceInfo:          product.PriceInfo,
		BaseComparisonUnit: product.BaseComparisonUnit,
		ChargedByWeight:    product.ChargedByWeight,
		OnSale:             product.OnSale,
		DiscountPercent:    product.DiscountPercent,
	}

	if product.PricePerKilo != nil {
		card.PricePerKilo = FormatISK(*product.PricePerKilo)
	}

	if guess, ok := guesses[product.ID]; ok {
		card.GuessValue = strconv.Itoa(guess.GuessPrice)
	}

	return card
}

func currentPlayCard(products []models.DailyGameProduct, guesses map[uint]models.GameGuess) (PlayCardView, int) {
	answered := 0
	for _, product := range products {
		if _, ok := guesses[product.ID]; ok {
			answered++
			continue
		}
		return playCardFromProduct(product, guesses), answered
	}

	if len(products) == 0 {
		return PlayCardView{}, answered
	}

	return playCardFromProduct(products[len(products)-1], guesses), answered
}
