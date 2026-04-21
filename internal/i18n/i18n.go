package i18n

import (
	"strconv"
	"strings"
	"time"
)

type Locale string

const (
	LocaleIS Locale = "is"
	LocaleEN Locale = "en"
)

type Copy struct {
	SiteTitle string

	NavHome        string
	NavPlay        string
	NavLeaderboard string
	NavAdmin       string
	NavAbout       string

	HomeTitle           string
	HomeIntro           string
	HomeDateLabel       string
	HomeGameReady       string
	HomeAutoSyncWaiting string
	HomeManualMode      string
	HomePlayLink        string
	HomeOpenGameLink    string
	HomeCreateGameLink  string
	HomeOpenAdminLink   string

	PlayNoGame string

	EmptyGameTitle     string
	EmptyGameMissing   string
	EmptyGameAutoSync  string
	EmptyGameManual    string
	EmptyGameOpenAdmin string
	EmptyGameBackHome  string

	GameHeading           string
	GameInstructions      string
	GameAnsweredLabel     string
	GameRemainingLabel    string
	GameProductLabel      string
	GameOnSaleLabel       string
	GameSoldByWeightLabel string
	GameGuessLabel        string
	GameSnapshotText      string
	GameContinue          string

	ResultsTitlePrefix     string
	ResultsIntro           string
	ResultsHeading         string
	ResultsScore           string
	ResultsTotalDifference string
	ResultsExactMatches    string
	ResultsYourRank        string
	ResultsOf              string
	ResultsYourAnswers     string
	ResultsLeaderboard     string
	ResultsYourGuess       string
	ResultsActualPrice     string
	ResultsExactSuffix     string
	ResultsYouMarker       string
	ResultsSpotOn          string
	ResultsOffSuffix       string

	LeaderboardTitle           string
	LeaderboardIntro           string
	LeaderboardNoEntries       string
	LeaderboardRank            string
	LeaderboardScore           string
	LeaderboardTotalDifference string
	LeaderboardExactMatches    string
	LeaderboardStatus          string
	LeaderboardYou             string

	AboutTitle        string
	AboutIntro        string
	AboutImportTitle  string
	AboutImportBody   string
	AboutSessionTitle string
	AboutSessionBody  string
	AboutFrontend     string
	AboutFrontendBody string

	AdminTitle         string
	AdminIntro         string
	AdminAutoSync      string
	AdminManualMode    string
	AdminDateLabel     string
	AdminReplaceNotice string
	AdminProduct       string
	AdminName          string
	AdminBrand         string
	AdminCategory      string
	AdminImageURL      string
	AdminPriceInfo     string
	AdminPrice         string
	AdminFooter        string
	AdminSave          string

	ErrorTitle string
	ErrorIntro string
	ErrorBack  string

	ValidationInvalidDate  string
	ValidationAdminRead    string
	ValidationReadGuess    string
	ValidationMissingGuess string
	ValidationGuessWhole   string
	ValidationInvalidItem  string
	ValidationGuessSave    string
	ValidationAdminSaved   string
	ValidationMissingName  string
	ValidationMissingPrice string
	ValidationPriceWhole   string
}

func ParseLocale(value string) Locale {
	switch Locale(strings.ToLower(strings.TrimSpace(value))) {
	case LocaleEN:
		return LocaleEN
	default:
		return LocaleIS
	}
}

func DetectPreferredLocale(acceptLanguage string) Locale {
	language := strings.ToLower(acceptLanguage)
	if strings.Contains(language, "en") {
		return LocaleEN
	}
	return LocaleIS
}

func Localize(locale Locale) Copy {
	switch locale {
	case LocaleEN:
		return copyEN
	default:
		return copyIS
	}
}

func Path(locale Locale, suffix string) string {
	base := "/" + string(ParseLocale(string(locale)))
	if suffix == "" || suffix == "/" {
		return base
	}
	if strings.HasPrefix(suffix, "/") {
		return base + suffix
	}
	return base + "/" + suffix
}

func HumanDate(locale Locale, value time.Time) string {
	months := map[Locale][]string{
		LocaleEN: {
			"", "January", "February", "March", "April", "May", "June",
			"July", "August", "September", "October", "November", "December",
		},
		LocaleIS: {
			"", "janúar", "febrúar", "mars", "apríl", "maí", "júní",
			"júlí", "ágúst", "september", "október", "nóvember", "desember",
		},
	}

	month := months[ParseLocale(string(locale))][int(value.Month())]
	if locale == LocaleEN {
		return strconv.Itoa(value.Day()) + " " + month + " " + strconv.Itoa(value.Year())
	}
	return strconv.Itoa(value.Day()) + ". " + month + " " + strconv.Itoa(value.Year())
}

func ProgressLabel(locale Locale, answered int, total int) string {
	if locale == LocaleEN {
		return strconv.Itoa(answered) + " of " + strconv.Itoa(total)
	}
	return strconv.Itoa(answered) + " af " + strconv.Itoa(total)
}
