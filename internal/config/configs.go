package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/coneno/logger"
	"github.com/influenzanet/user-management-service/pkg/models"
	"github.com/influenzanet/user-management-service/pkg/utils"
)

// Config is the structure that holds all global configuration data
type WhatsAppConfig struct {
	Enabled                  bool
	ApiToken                 string
	PhoneNumberID            string
	VerificationTemplateName string
	VerificationTemplateLang string
	// Languages the verification template is approved in on Meta's side; always contains
	// VerificationTemplateLang. A user's language outside this list falls back to it.
	VerificationTemplateLangs []string
	ApiVersion                string
	// Country calling codes ("+39") a phone number may have; empty accepts every country.
	AllowedPhoneCountryCodes []string
	// Only mobile phone numbers are accepted.
	MobilePhonesOnly bool
}
type Config struct {
	LogLevel    logger.LogLevel
	Port        string
	ServiceURLs struct {
		MessagingService string
		LoggingService   string
		StudyService     string
	}
	UserDBConfig                      models.DBConfig
	GlobalDBConfig                    models.DBConfig
	Intervals                         models.Intervals
	NewUserCountLimit                 int64
	CleanUpUnverifiedUsersAfter       int64
	ReminderToUnverifiedAccountsAfter int64
	NotifyInactiveUsersAfter          int64
	DeleteAccountAfterNotifyingUser   int64

	WeekDayStrategy utils.WeekDayStrategy

	DisableTimerTask bool
	WhatsApp         WhatsAppConfig
}

func InitConfig() Config {
	conf := Config{}
	conf.Port = os.Getenv(ENV_USER_MANAGEMENT_LISTEN_PORT)
	conf.ServiceURLs.MessagingService = os.Getenv(ENV_ADDR_MESSAGING_SERVICE)
	conf.ServiceURLs.LoggingService = os.Getenv(ENV_ADDR_LOGGING_SERVICE)
	conf.ServiceURLs.StudyService = os.Getenv(ENV_ADDR_STUDY_SERVICE)
	if conf.ServiceURLs.StudyService == "" {
		logger.Warning.Printf("Address of study service: not provided, can not connect to study service")
	}

	// WhatsApp configuration
	conf.WhatsApp.ApiToken = os.Getenv(ENV_WHATSAPP_TOKEN)
	conf.WhatsApp.PhoneNumberID = os.Getenv(ENV_WHATSAPP_PHONE_NUMBER_ID)
	conf.WhatsApp.VerificationTemplateName = os.Getenv(ENV_WHATSAPP_VERIFICATION_TEMPLATE_NAME)
	conf.WhatsApp.VerificationTemplateLang = os.Getenv(ENV_WHATSAPP_VERIFICATION_TEMPLATE_LANG)
	conf.WhatsApp.ApiVersion = os.Getenv(ENV_WHATSAPP_API_VERSION)
	conf.WhatsApp.VerificationTemplateLangs = verificationTemplateLangs(os.Getenv(ENV_WHATSAPP_VERIFICATION_TEMPLATE_LANGS), conf.WhatsApp.VerificationTemplateLang)

	// A value that cannot be read stops the service: guessing would either open the phone
	// endpoints to every country or close them to all.
	allowedCountryCodes, err := parsePhoneCountryCodes(os.Getenv(ENV_WHATSAPP_ALLOWED_PHONE_COUNTRY_CODES))
	if err != nil {
		logger.Error.Fatal(err.Error())
	}
	conf.WhatsApp.AllowedPhoneCountryCodes = allowedCountryCodes
	mobileOnly, err := parseMobilePhonesOnly(os.Getenv(ENV_WHATSAPP_MOBILE_PHONES_ONLY))
	if err != nil {
		logger.Error.Fatal(err.Error())
	}
	conf.WhatsApp.MobilePhonesOnly = mobileOnly

	whatsAppFlag := os.Getenv(ENV_WHATSAPP_ENABLED)
	conf.WhatsApp.Enabled = whatsAppEnabled(whatsAppFlag, conf.WhatsApp)
	if whatsAppFlag != "true" {
		logger.Info.Printf("WhatsApp disabled by %s (set it to \"true\" to enable)", ENV_WHATSAPP_ENABLED)
	} else if conf.WhatsApp.Enabled {
		logger.Info.Printf("WhatsApp enabled, verification template languages: %s", strings.Join(conf.WhatsApp.VerificationTemplateLangs, ","))
		if len(conf.WhatsApp.AllowedPhoneCountryCodes) == 0 {
			logger.Info.Printf("Phone numbers accepted from every country (%s not set)", ENV_WHATSAPP_ALLOWED_PHONE_COUNTRY_CODES)
		} else {
			logger.Info.Printf("Phone numbers accepted only with country codes: %s", strings.Join(conf.WhatsApp.AllowedPhoneCountryCodes, ","))
		}
		if conf.WhatsApp.MobilePhonesOnly {
			logger.Info.Printf("Only mobile phone numbers accepted (%s)", ENV_WHATSAPP_MOBILE_PHONES_ONLY)
		}
	}
	for _, problem := range whatsAppProblems(whatsAppFlag, conf.WhatsApp) {
		logger.Warning.Print(problem)
	}

	conf.LogLevel = getLogLevel()
	conf.UserDBConfig = GetUserDBConfig()
	conf.GlobalDBConfig = GetGlobalDBConfig()
	conf.Intervals = getIntervalsConfig()

	rl, err := strconv.Atoi(os.Getenv(ENV_NEW_USER_RATE_LIMIT))
	if err != nil {
		logger.Error.Fatal(ENV_NEW_USER_RATE_LIMIT, ":"+err.Error())
	}
	conf.NewUserCountLimit = int64(rl)

	cleanUpThreshold, err := strconv.Atoi(os.Getenv(ENV_CLEAN_UP_UNVERIFIED_USERS_AFTER))
	if err != nil {
		logger.Error.Fatal(ENV_CLEAN_UP_UNVERIFIED_USERS_AFTER, ":"+err.Error())
	}
	conf.CleanUpUnverifiedUsersAfter = int64(cleanUpThreshold)

	reminderToUnverifiedAccountsAfter, err := strconv.Atoi(os.Getenv(ENV_SEND_REMINDER_TO_UNVERIFIED_USERS_AFTER))
	if err != nil {
		logger.Error.Fatal(ENV_SEND_REMINDER_TO_UNVERIFIED_USERS_AFTER + ": " + err.Error())
	}
	conf.ReminderToUnverifiedAccountsAfter = int64(reminderToUnverifiedAccountsAfter)

	notifyInactiveUsersAfter, err := strconv.Atoi(os.Getenv(ENV_NOTIFY_INACTIVE_USERS_AFTER))
	if err != nil {
		logger.Info.Printf(ENV_NOTIFY_INACTIVE_USERS_AFTER + ": not provided, inactive users will be ignored")
		conf.NotifyInactiveUsersAfter = defaultNotifyInactiveUsersAfter
	}
	conf.NotifyInactiveUsersAfter = int64(notifyInactiveUsersAfter)

	deleteAccountAfterNotifyingUser, err := strconv.Atoi(os.Getenv(ENV_DELETE_ACCOUNT_AFTER_NOTIFYING_USER))
	if err != nil {
		logger.Info.Printf(ENV_DELETE_ACCOUNT_AFTER_NOTIFYING_USER + ": not provided, inactive users will be ignored")
		conf.DeleteAccountAfterNotifyingUser = defaultDeleteAccountAfterNotifyingUser
	}
	conf.DeleteAccountAfterNotifyingUser = int64(deleteAccountAfterNotifyingUser)

	conf.WeekDayStrategy = GetWeekDayStrategy()

	conf.DisableTimerTask = os.Getenv(ENV_DISABLE_TIMER_TASK) == "true"
	return conf
}

// Get Weekday attribution strategy
func GetWeekDayStrategy() utils.WeekDayStrategy {

	wday := os.Getenv(ENV_WEEKDAY_ASSIGNATION_WEIGHTS)
	if wday == "" {
		return utils.CreateWeekdayDefaultStrategy()
	}
	w, err := utils.ParseWeeklyWeight(wday)
	if err != nil {
		logger.Error.Fatalf("%s : %s", ENV_WEEKDAY_ASSIGNATION_WEIGHTS, err)
	}

	strategy := utils.CreateWeekdayWeightedStrategy(w)
	logger.Info.Printf("Weekday Strategy initialized: %s", strategy.String())
	return strategy
}

func getLogLevel() logger.LogLevel {
	switch os.Getenv(ENV_LOG_LEVEL) {
	case "debug":
		return logger.LEVEL_DEBUG
	case "info":
		return logger.LEVEL_INFO
	case "error":
		return logger.LEVEL_ERROR
	case "warning":
		return logger.LEVEL_WARNING
	default:
		return logger.LEVEL_INFO
	}
}

func getIntervalsConfig() models.Intervals {
	intervals := models.Intervals{
		TokenExpiryInterval:      time.Minute * time.Duration(defaultTokenExpirationMin),
		VerificationCodeLifetime: defaultVerificationCodeLifetime,
		MaxVerificationAttempts:  defaultMaxVerificationAttempts,
	}

	accessTokenExpiration, err := strconv.Atoi(os.Getenv(ENV_TOKEN_EXPIRATION_MIN))
	if err != nil {
		logger.Info.Printf("using default token expiration: %s", intervals.TokenExpiryInterval)
	} else {
		intervals.TokenExpiryInterval = time.Minute * time.Duration(accessTokenExpiration)
	}

	newVerificationCodeLifetime, err := strconv.Atoi(os.Getenv(ENV_VERIFICATION_CODE_LIFETIME))
	if err != nil {
		logger.Info.Println("using default verification code lifetime")
	} else {
		intervals.VerificationCodeLifetime = int64(newVerificationCodeLifetime)
	}

	maxVerificationAttempts, err := strconv.Atoi(os.Getenv(ENV_MAX_VERIFICATION_ATTEMPTS))
	if err != nil {
		logger.Info.Println("using default max verification attempts")
	} else {
		intervals.MaxVerificationAttempts = maxVerificationAttempts
	}

	intervals.InvitationTokenLifetime = parseEnvDuration(ENV_TOKEN_INVITATION_LIFETIME, defaultInvitationTokenLifetime, "m")

	intervals.ContactVerificationTokenLifetime = parseEnvDuration(ENV_TOKEN_CONTACT_VERIFICATION_LIFETIME, defaultContactVerificationTokenLifetime, "m")

	return intervals
}

// whatsAppEnabled reports whether WhatsApp is on: the platform switch must be exactly "true"
// (the same rule messaging-service applies) and the configuration needed to send the
// verification template must be complete.
func whatsAppEnabled(flag string, conf WhatsAppConfig) bool {
	if flag != "true" {
		return false
	}
	return conf.ApiToken != "" && conf.PhoneNumberID != "" && conf.VerificationTemplateName != "" &&
		conf.VerificationTemplateLang != ""
}

// verificationTemplateLangs parses the comma-separated list of languages the verification
// template is available in and makes sure the configured default is among them. Entries are
// written in Meta's form ("en_US"); a hyphenated region ("de-CH") is accepted and normalised.
func verificationTemplateLangs(list, defaultLang string) []string {
	langs := []string{}
	for _, l := range strings.Split(list, ",") {
		if l = strings.ReplaceAll(strings.TrimSpace(l), "-", "_"); l != "" {
			langs = append(langs, l)
		}
	}
	defaultLang = strings.ReplaceAll(strings.TrimSpace(defaultLang), "-", "_")
	for _, l := range langs {
		if strings.EqualFold(l, defaultLang) {
			return langs
		}
	}
	if defaultLang == "" {
		return langs
	}
	return append(langs, defaultLang)
}
