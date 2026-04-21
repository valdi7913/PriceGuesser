package viewmodel

import (
	"strconv"
	"strings"
	"time"

	"PriceGuesser/internal/game"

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
	GameDate        string
	Submitted       bool
	TotalDifference int
	ExactMatches    int
	ValidationErr   string
	Cards           []PlayCardView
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
	ActualPrice        int
	Difference         int
	IsExact            bool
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
	cards := make([]PlayCardView, 0, len(state.Products))
	for _, product := range state.Products {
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

		if guess, ok := state.GuessByID[product.ID]; ok {
			card.GuessValue = strconv.Itoa(guess.GuessPrice)
			card.ActualPrice = guess.ActualPrice
			card.Difference = guess.Difference
			card.IsExact = guess.IsExact
		}

		cards = append(cards, card)
	}

	return PlayPanelView{
		GameDate:        humanDate(state.GameDate),
		Submitted:       state.Attempt.SubmittedAt != nil,
		TotalDifference: state.Attempt.TotalDifference,
		ExactMatches:    state.Attempt.ExactMatches,
		ValidationErr:   state.ValidationErr,
		Cards:           cards,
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
