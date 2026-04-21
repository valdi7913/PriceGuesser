package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"PriceGuesser/internal/game"
	"PriceGuesser/internal/models"
	vm "PriceGuesser/internal/viewmodel"
	"PriceGuesser/templates/components"
	"PriceGuesser/templates/pages"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"
)

type Handlers struct {
	gameService       *game.Service
	sessionCookieName string
	sessionCookiePath string
	sessionSecure     bool
}

func NewHandlers(gameService *game.Service, sessionCookieName, sessionCookiePath string, sessionSecure bool) *Handlers {
	return &Handlers{
		gameService:       gameService,
		sessionCookieName: sessionCookieName,
		sessionCookiePath: sessionCookiePath,
		sessionSecure:     sessionSecure,
	}
}

func (h *Handlers) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.index)
	r.Get("/about", h.about)
	r.Get("/play", h.play)
	r.Post("/play/submit", h.submit)
	r.Get("/results", h.results)
	r.Get("/admin", h.admin)
	r.Post("/admin", h.saveAdmin)
	return r
}

func (h *Handlers) index(w http.ResponseWriter, r *http.Request) {
	gameDate := h.gameService.Today()
	existing, err := h.gameService.LoadGameForDate(r.Context(), gameDate)
	if err != nil {
		h.renderError(w, r, err)
		return
	}

	hasGame := existing != nil && len(existing.Products) > 0
	h.render(w, r, pages.Index(vm.BuildHomeView(gameDate, hasGame, h.gameService.AutoSyncEnabled())))
}

func (h *Handlers) about(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, pages.About(vm.BuildAboutView(h.gameService.Today())))
}

func (h *Handlers) play(w http.ResponseWriter, r *http.Request) {
	sessionID, err := h.ensureBrowserSession(w, r)
	if err != nil {
		h.renderError(w, r, err)
		return
	}

	state, err := h.gameService.CurrentPlayState(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, game.ErrGameNotConfigured) {
			h.render(w, r, pages.Play(vm.BuildEmptyPlayPageView(h.gameService.Today(), h.gameService.AutoSyncEnabled())))
			return
		}
		h.renderError(w, r, err)
		return
	}

	view := vm.BuildPlayPageView(state)
	view.AutoSyncEnabled = h.gameService.AutoSyncEnabled()
	if state.Attempt.SubmittedAt != nil {
		http.Redirect(w, r, "/results", http.StatusSeeOther)
		return
	}
	h.render(w, r, pages.Play(view))
}

func (h *Handlers) submit(w http.ResponseWriter, r *http.Request) {
	sessionID, err := h.ensureBrowserSession(w, r)
	if err != nil {
		h.renderError(w, r, err)
		return
	}

	state, err := h.gameService.CurrentPlayState(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, game.ErrGameNotConfigured) {
			w.WriteHeader(http.StatusConflict)
			h.render(w, r, components.EmptyGamePanel(vm.BuildEmptyPlayPageView(h.gameService.Today(), h.gameService.AutoSyncEnabled())))
			return
		}
		h.renderError(w, r, err)
		return
	}

	if err := r.ParseForm(); err != nil {
		h.renderPartialValidation(w, r, state, "Could not read the submitted guesses.")
		return
	}

	productIDText := strings.TrimSpace(r.FormValue("product_id"))
	productIDNumber, err := strconv.ParseUint(productIDText, 10, 64)
	if err != nil || productIDNumber == 0 {
		h.renderPartialValidation(w, r, state, "The submitted product was invalid.")
		return
	}

	rawGuess := strings.TrimSpace(r.FormValue(vm.GuessFieldName(uint(productIDNumber))))
	if rawGuess == "" {
		h.renderPartialValidation(w, r, state, "Enter a guess before continuing.")
		return
	}

	guessValue, err := strconv.Atoi(rawGuess)
	if err != nil || guessValue < 0 {
		h.renderPartialValidation(w, r, state, "Guesses must be whole króna amounts.")
		return
	}

	_, completed, err := h.gameService.SaveGuess(r.Context(), sessionID, uint(productIDNumber), guessValue)
	if err != nil {
		if errors.Is(err, game.ErrAlreadySubmitted) {
			http.Redirect(w, r, "/results", http.StatusSeeOther)
			return
		}

		h.renderPartialValidation(w, r, withGuessValue(state, uint(productIDNumber), rawGuess), "The guess could not be saved. Try again.")
		return
	}

	if completed {
		http.Redirect(w, r, "/results", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/play", http.StatusSeeOther)
}

func (h *Handlers) results(w http.ResponseWriter, r *http.Request) {
	sessionID, err := h.ensureBrowserSession(w, r)
	if err != nil {
		h.renderError(w, r, err)
		return
	}

	state, err := h.gameService.Results(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, game.ErrGameNotConfigured) || errors.Is(err, game.ErrResultsNotReady) {
			http.Redirect(w, r, "/play", http.StatusSeeOther)
			return
		}
		h.renderError(w, r, err)
		return
	}

	h.render(w, r, pages.Results(vm.BuildResultsPageView(state)))
}

func (h *Handlers) admin(w http.ResponseWriter, r *http.Request) {
	date, err := h.parseAdminDate(r.URL.Query().Get("date"))
	if err != nil {
		h.render(w, r, pages.Admin(vm.BuildAdminViewFromInputs(h.gameService.Today(), blankAdminProducts(), false, h.gameService.AutoSyncEnabled(), "", "Enter a valid date in YYYY-MM-DD format.")))
		return
	}

	view, err := h.buildAdminView(r.Context(), date, "", "")
	if err != nil {
		h.renderError(w, r, err)
		return
	}

	h.render(w, r, pages.Admin(view))
}

func (h *Handlers) saveAdmin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.render(w, r, pages.Admin(vm.BuildAdminViewFromInputs(h.gameService.Today(), blankAdminProducts(), false, h.gameService.AutoSyncEnabled(), "", "Could not read the admin form.")))
		return
	}

	date, err := h.parseAdminDate(strings.TrimSpace(r.FormValue("game_date")))
	if err != nil {
		h.render(w, r, pages.Admin(vm.BuildAdminViewFromInputs(h.gameService.Today(), blankAdminProducts(), false, h.gameService.AutoSyncEnabled(), "", "Enter a valid date in YYYY-MM-DD format.")))
		return
	}

	products, input, validationErr := parseAdminProducts(r)
	if validationErr != "" {
		existing, err := h.gameService.LoadGameForDate(r.Context(), date)
		if err != nil {
			h.renderError(w, r, err)
			return
		}
		h.render(w, r, pages.Admin(vm.BuildAdminViewFromInputs(date, input, existing != nil && len(existing.Products) > 0, h.gameService.AutoSyncEnabled(), "", validationErr)))
		return
	}

	if err := h.gameService.SaveManualGame(r.Context(), date, products); err != nil {
		h.render(w, r, pages.Admin(vm.BuildAdminViewFromInputs(date, input, false, h.gameService.AutoSyncEnabled(), "", err.Error())))
		return
	}

	view, err := h.buildAdminView(r.Context(), date, "Daily game saved.", "")
	if err != nil {
		h.renderError(w, r, err)
		return
	}

	h.render(w, r, pages.Admin(view))
}

func (h *Handlers) ensureBrowserSession(w http.ResponseWriter, r *http.Request) (string, error) {
	rawSessionID := ""
	if cookie, err := r.Cookie(h.sessionCookieName); err == nil {
		rawSessionID = cookie.Value
	}

	sessionID, created, err := h.gameService.EnsureSession(r.Context(), rawSessionID)
	if err != nil {
		return "", fmt.Errorf("ensure session: %w", err)
	}

	if created || rawSessionID != sessionID {
		http.SetCookie(w, &http.Cookie{
			Name:     h.sessionCookieName,
			Value:    sessionID,
			Path:     h.sessionCookiePath,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   h.sessionSecure,
			MaxAge:   int((365 * 24 * time.Hour).Seconds()),
		})
	}

	return sessionID, nil
}

func (h *Handlers) todayGameDate(r *http.Request) (time.Time, error) {
	game, err := h.gameService.EnsureTodayGame(r.Context())
	if err != nil {
		return time.Time{}, err
	}
	return game.GameDate, nil
}

func (h *Handlers) render(w http.ResponseWriter, r *http.Request, component templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := component.Render(r.Context(), w); err != nil {
		http.Error(w, "render failed", http.StatusInternalServerError)
	}
}

func (h *Handlers) renderPartialValidation(w http.ResponseWriter, r *http.Request, state game.PlayState, message string) {
	state.ValidationErr = message
	page := vm.BuildPlayPageView(state)
	page.AutoSyncEnabled = h.gameService.AutoSyncEnabled()
	h.render(w, r, pages.Play(page))
}

func (h *Handlers) renderError(w http.ResponseWriter, r *http.Request, err error) {
	w.WriteHeader(http.StatusInternalServerError)
	h.render(w, r, pages.Error(err.Error()))
}

func withGuessValue(state game.PlayState, productID uint, value string) game.PlayState {
	if state.GuessByID == nil {
		state.GuessByID = map[uint]models.GameGuess{}
	}

	if strings.TrimSpace(value) == "" {
		delete(state.GuessByID, productID)
		return state
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return state
	}

	guess := state.GuessByID[productID]
	guess.DailyGameProductID = productID
	guess.GuessPrice = parsed
	state.GuessByID[productID] = guess
	return state
}

func (h *Handlers) buildAdminView(ctx context.Context, date time.Time, saveMessage string, errorMessage string) (vm.AdminView, error) {
	existing, err := h.gameService.LoadGameForDate(ctx, date)
	if err != nil {
		return vm.AdminView{}, err
	}

	if existing == nil || len(existing.Products) == 0 {
		return vm.BuildAdminViewFromInputs(date, blankAdminProducts(), false, h.gameService.AutoSyncEnabled(), saveMessage, errorMessage), nil
	}

	products := make([]vm.AdminProductView, 0, len(existing.Products))
	for _, product := range existing.Products {
		products = append(products, vm.AdminProductView{
			Index:        product.DisplayOrder,
			Name:         product.Name,
			Brand:        product.Brand,
			CategoryPath: product.CategoryPath,
			ImageURL:     product.ImageURL,
			PriceInfo:    product.PriceInfo,
			Price:        strconv.Itoa(product.EffectivePrice),
		})
	}

	return vm.BuildAdminViewFromInputs(date, products, true, h.gameService.AutoSyncEnabled(), saveMessage, errorMessage), nil
}

func (h *Handlers) parseAdminDate(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return h.gameService.Today(), nil
	}

	date, err := time.ParseInLocation("2006-01-02", value, h.gameService.Today().Location())
	if err != nil {
		return time.Time{}, err
	}

	return date, nil
}

func parseAdminProducts(r *http.Request) ([]game.ManualProductInput, []vm.AdminProductView, string) {
	products := make([]game.ManualProductInput, 0, 3)
	input := make([]vm.AdminProductView, 0, 3)

	for i := 1; i <= 3; i++ {
		name := strings.TrimSpace(r.FormValue(adminFieldName("name", i)))
		brand := strings.TrimSpace(r.FormValue(adminFieldName("brand", i)))
		categoryPath := strings.TrimSpace(r.FormValue(adminFieldName("category", i)))
		imageURL := strings.TrimSpace(r.FormValue(adminFieldName("image_url", i)))
		priceInfo := strings.TrimSpace(r.FormValue(adminFieldName("price_info", i)))
		priceText := strings.TrimSpace(r.FormValue(adminFieldName("price", i)))

		input = append(input, vm.AdminProductView{
			Index:        i,
			Name:         name,
			Brand:        brand,
			CategoryPath: categoryPath,
			ImageURL:     imageURL,
			PriceInfo:    priceInfo,
			Price:        priceText,
		})

		if name == "" {
			return nil, input, fmt.Sprintf("Product %d is missing a name.", i)
		}
		if priceText == "" {
			return nil, input, fmt.Sprintf("Product %d is missing a price.", i)
		}

		price, err := strconv.Atoi(priceText)
		if err != nil || price < 0 {
			return nil, input, fmt.Sprintf("Product %d needs a whole króna price.", i)
		}

		products = append(products, game.ManualProductInput{
			Name:         name,
			Brand:        brand,
			CategoryPath: categoryPath,
			ImageURL:     imageURL,
			PriceInfo:    priceInfo,
			Price:        price,
		})
	}

	return products, input, ""
}

func blankAdminProducts() []vm.AdminProductView {
	return []vm.AdminProductView{
		{Index: 1},
		{Index: 2},
		{Index: 3},
	}
}

func adminFieldName(field string, index int) string {
	return fmt.Sprintf("%s_%d", field, index)
}
