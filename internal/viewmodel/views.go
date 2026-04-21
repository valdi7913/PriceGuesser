package viewmodel

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"PriceGuesser/internal/game"
	"PriceGuesser/internal/i18n"
	"PriceGuesser/internal/models"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var iskPrinter = message.NewPrinter(language.Icelandic)

type BaseView struct {
	Locale      i18n.Locale
	Copy        i18n.Copy
	CurrentPath string
}

type HomeView struct {
	BaseView
	GameDate        string
	HasGame         bool
	AutoSyncEnabled bool
}

type AboutView struct {
	BaseView
	GameDate string
	Intro    string
}

type PlayPageView struct {
	BaseView
	GameDate        string
	HasGame         bool
	AutoSyncEnabled bool
	Panel           PlayPanelView
}

type PlayPanelView struct {
	BaseView
	GameDate       string
	AnsweredCount  int
	RemainingCount int
	TotalCount     int
	Current        PlayCardView
	ValidationErr  string
}

type ResultsPageView struct {
	BaseView
	GameDate string
	Panel    ResultsPanelView
}

type LeaderboardPageView struct {
	BaseView
	GameDate     string
	HasGame      bool
	Rank         int
	TotalPlayers int
	Rows         []LeaderboardRowView
}

type ResultsPanelView struct {
	BaseView
	GameDate        string
	Score           int64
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
	Score           int64
	TotalDifference int
	ExactMatches    int
	IsCurrent       bool
}

type AdminView struct {
	BaseView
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

func BuildHomeView(locale i18n.Locale, currentPath string, date time.Time, hasGame bool, autoSyncEnabled bool) HomeView {
	return HomeView{
		BaseView:        newBaseView(locale, currentPath),
		GameDate:        humanDate(locale, date),
		HasGame:         hasGame,
		AutoSyncEnabled: autoSyncEnabled,
	}
}

func BuildAboutView(locale i18n.Locale, currentPath string, date time.Time) AboutView {
	base := newBaseView(locale, currentPath)
	return AboutView{
		BaseView: base,
		GameDate: humanDate(locale, date),
		Intro:    fmt.Sprintf(base.Copy.AboutIntro, humanDate(locale, date)),
	}
}

func BuildPlayPageView(locale i18n.Locale, currentPath string, state game.PlayState) PlayPageView {
	base := newBaseView(locale, currentPath)
	return PlayPageView{
		BaseView: base,
		GameDate: humanDate(locale, state.GameDate),
		HasGame:  true,
		Panel:    BuildPlayPanelView(locale, currentPath, state),
	}
}

func BuildEmptyPlayPageView(locale i18n.Locale, currentPath string, date time.Time, autoSyncEnabled bool) PlayPageView {
	return PlayPageView{
		BaseView:        newBaseView(locale, currentPath),
		GameDate:        humanDate(locale, date),
		HasGame:         false,
		AutoSyncEnabled: autoSyncEnabled,
	}
}

func BuildPlayPanelView(locale i18n.Locale, currentPath string, state game.PlayState) PlayPanelView {
	current, answeredCount := currentPlayCard(state.Products, state.GuessByID)
	return PlayPanelView{
		BaseView:       newBaseView(locale, currentPath),
		GameDate:       humanDate(locale, state.GameDate),
		AnsweredCount:  answeredCount,
		RemainingCount: len(state.Products) - answeredCount,
		TotalCount:     len(state.Products),
		Current:        current,
		ValidationErr:  state.ValidationErr,
	}
}

func BuildResultsPageView(locale i18n.Locale, currentPath string, state game.ResultsState) ResultsPageView {
	return ResultsPageView{
		BaseView: newBaseView(locale, currentPath),
		GameDate: humanDate(locale, state.GameDate),
		Panel:    BuildResultsPanelView(locale, currentPath, state),
	}
}

func BuildResultsPanelView(locale i18n.Locale, currentPath string, state game.ResultsState) ResultsPanelView {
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
			Score:           entry.Score,
			TotalDifference: entry.TotalDifference,
			ExactMatches:    entry.ExactMatches,
			IsCurrent:       entry.IsCurrent,
		})
	}

	return ResultsPanelView{
		BaseView:        newBaseView(locale, currentPath),
		GameDate:        humanDate(locale, state.GameDate),
		Score:           state.Attempt.Score,
		TotalDifference: state.Attempt.TotalDifference,
		ExactMatches:    state.Attempt.ExactMatches,
		Rank:            state.Rank,
		TotalPlayers:    state.TotalPlayers,
		Cards:           cards,
		Leaderboard:     leaderboard,
	}
}

func BuildLeaderboardPageView(locale i18n.Locale, currentPath string, state game.LeaderboardState) LeaderboardPageView {
	rows := make([]LeaderboardRowView, 0, len(state.Leaderboard))
	for _, entry := range state.Leaderboard {
		rows = append(rows, LeaderboardRowView{
			Rank:            entry.Rank,
			Score:           entry.Score,
			TotalDifference: entry.TotalDifference,
			ExactMatches:    entry.ExactMatches,
			IsCurrent:       entry.IsCurrent,
		})
	}

	return LeaderboardPageView{
		BaseView:     newBaseView(locale, currentPath),
		GameDate:     humanDate(locale, state.GameDate),
		HasGame:      state.HasGame,
		Rank:         state.Rank,
		TotalPlayers: state.TotalPlayers,
		Rows:         rows,
	}
}

func BuildAdminView(locale i18n.Locale, currentPath string, date time.Time, existingProducts int, autoSyncEnabled bool) AdminView {
	products := make([]AdminProductView, 0, 3)
	for i := 1; i <= 3; i++ {
		products = append(products, AdminProductView{Index: i})
	}

	return AdminView{
		BaseView:        newBaseView(locale, currentPath),
		TargetDate:      date.Format("2006-01-02"),
		HasExistingGame: existingProducts > 0,
		AutoSyncEnabled: autoSyncEnabled,
		Products:        products,
	}
}

func BuildAdminViewFromInputs(locale i18n.Locale, currentPath string, date time.Time, products []AdminProductView, hasExistingGame bool, autoSyncEnabled bool, saveMessage string, errorMessage string) AdminView {
	return AdminView{
		BaseView:        newBaseView(locale, currentPath),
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

func FormatNumber(value int64) string {
	return iskPrinter.Sprintf("%d", value)
}

func FormatDiff(value int) string {
	if value == 0 {
		return "Spot on"
	}
	return iskPrinter.Sprintf("%d kr. off", value)
}

func FormatDiffFor(locale i18n.Locale, value int) string {
	copy := i18n.Localize(locale)
	if value == 0 {
		return copy.ResultsSpotOn
	}
	return iskPrinter.Sprintf("%d kr. %s", value, copy.ResultsOffSuffix)
}

func GuessFieldName(id uint) string {
	return "guess_" + strconv.FormatUint(uint64(id), 10)
}

func LocalePath(locale i18n.Locale, suffix string) string {
	return i18n.Path(locale, suffix)
}

func AlternateLocalePath(base BaseView) string {
	target := i18n.LocaleEN
	if base.Locale == i18n.LocaleEN {
		target = i18n.LocaleIS
	}

	path := strings.TrimSpace(base.CurrentPath)
	if path == "" || path == "/" {
		return i18n.Path(target, "/")
	}

	for _, locale := range []i18n.Locale{i18n.LocaleIS, i18n.LocaleEN} {
		prefix := "/" + string(locale)
		if path == prefix {
			return i18n.Path(target, "/")
		}
		if strings.HasPrefix(path, prefix+"/") {
			return i18n.Path(target, strings.TrimPrefix(path, prefix))
		}
	}

	return i18n.Path(target, path)
}

func AlternateLocaleLabel(base BaseView) string {
	if base.Locale == i18n.LocaleEN {
		return "IS"
	}
	return "EN"
}

func Progress(locale i18n.Locale, answered int, total int) string {
	return i18n.ProgressLabel(locale, answered, total)
}

func humanDate(locale i18n.Locale, value time.Time) string {
	return i18n.HumanDate(locale, value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func newBaseView(locale i18n.Locale, currentPath string) BaseView {
	resolved := i18n.ParseLocale(string(locale))
	return BaseView{
		Locale:      resolved,
		Copy:        i18n.Localize(resolved),
		CurrentPath: currentPath,
	}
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
