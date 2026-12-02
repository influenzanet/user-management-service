package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/influenzanet/user-management-service/pkg/utils"
	"github.com/nyaruka/phonenumbers"
)

// WhatsAppSettings is the one place where user-management decides whether WhatsApp is on for
// an instance, and with which settings. Every check takes the instance it works on. Today all
// instances share the configuration read from the environment at start-up, so the instance is
// not read yet: when the configuration moves to the database, only this type changes.
type WhatsAppSettings struct {
	conf WhatsAppConfig
}

// NewWhatsAppSettings serves conf, as decided by InitConfig, to every instance.
func NewWhatsAppSettings(conf WhatsAppConfig) WhatsAppSettings {
	return WhatsAppSettings{conf: conf}
}

// Enabled reports whether WhatsApp is on for the instance: the switch is "true" and the
// configuration needed to send the verification template is complete (see whatsAppEnabled).
func (s WhatsAppSettings) Enabled(instanceID string) bool {
	return s.conf.Enabled
}

// ForInstance returns the WhatsApp settings of the instance.
func (s WhatsAppSettings) ForInstance(instanceID string) WhatsAppConfig {
	return s.conf
}

// AllowedPhoneCountryCodes returns the country calling codes ("+39") a phone number may have on
// the instance; empty means every country. The caller gets its own copy.
func (s WhatsAppSettings) AllowedPhoneCountryCodes(instanceID string) []string {
	return append([]string{}, s.conf.AllowedPhoneCountryCodes...)
}

// PhoneCountryAllowed tells whether the instance accepts phone, a number in any form
// utils.NormalizePhone reads, for its country calling code. With no list every valid number is
// accepted; with a list, a number that cannot be read is not.
func (s WhatsAppSettings) PhoneCountryAllowed(instanceID string, phone string) bool {
	allowed := s.conf.AllowedPhoneCountryCodes
	if len(allowed) == 0 {
		return true
	}
	code := utils.PhoneCountryCode(phone)
	for _, c := range allowed {
		if c == code {
			return true
		}
	}
	return false
}

// MobilePhonesOnly tells whether the instance accepts only mobile phone numbers.
func (s WhatsAppSettings) MobilePhonesOnly(instanceID string) bool {
	return s.conf.MobilePhonesOnly
}

// PhoneTypeAllowed tells whether the instance accepts phone, a number in any form
// utils.NormalizePhone reads, for its type: any type, or only a mobile number when the instance
// takes mobile numbers only (see utils.IsMobilePhone).
func (s WhatsAppSettings) PhoneTypeAllowed(instanceID string, phone string) bool {
	return !s.conf.MobilePhonesOnly || utils.IsMobilePhone(phone)
}

// parseMobilePhonesOnly reads ENV_WHATSAPP_MOBILE_PHONES_ONLY: "true" turns the rule on, unset,
// empty or "false" leaves it off. Anything else is an error rather than a guess, since a typo
// ("True", "yes") would otherwise silently drop the rule.
func parseMobilePhonesOnly(value string) (bool, error) {
	switch strings.TrimSpace(value) {
	case "true":
		return true, nil
	case "", "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s: %q is not \"true\" or \"false\"", ENV_WHATSAPP_MOBILE_PHONES_ONLY, value)
	}
}

// parsePhoneCountryCodes reads the list of ENV_WHATSAPP_ALLOWED_PHONE_COUNTRY_CODES: country
// calling codes separated by commas, with or without "+" ("+39, 41"), returned as "+<digits>"
// without duplicates. Every entry must be a calling code in use; an empty list (nothing set)
// means every country.
func parsePhoneCountryCodes(list string) ([]string, error) {
	codes := []string{}
	for _, entry := range strings.Split(list, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		digits := strings.TrimPrefix(entry, "+")
		n, err := strconv.Atoi(digits)
		if err != nil || digits == "" || digits[0] < '1' || digits[0] > '9' ||
			phonenumbers.GetRegionCodeForCountryCode(n) == phonenumbers.UNKNOWN_REGION {
			return nil, fmt.Errorf("%s: %q is not a country calling code (expected e.g. \"+39\" or \"+39,+41\")",
				ENV_WHATSAPP_ALLOWED_PHONE_COUNTRY_CODES, entry)
		}
		code := "+" + strconv.Itoa(n)
		duplicate := false
		for _, c := range codes {
			duplicate = duplicate || c == code
		}
		if !duplicate {
			codes = append(codes, code)
		}
	}
	return codes, nil
}

// whatsAppProblems lists what is incomplete or incoherent in the WhatsApp configuration, one
// line per problem, naming the variables and never printing a credential.
func whatsAppProblems(flag string, conf WhatsAppConfig) []string {
	problems := []string{}
	if flag == "true" {
		missing := []string{}
		for _, v := range []struct{ name, value string }{
			{ENV_WHATSAPP_TOKEN, conf.ApiToken},
			{ENV_WHATSAPP_PHONE_NUMBER_ID, conf.PhoneNumberID},
			{ENV_WHATSAPP_VERIFICATION_TEMPLATE_NAME, conf.VerificationTemplateName},
			{ENV_WHATSAPP_VERIFICATION_TEMPLATE_LANG, conf.VerificationTemplateLang},
		} {
			if v.value == "" {
				missing = append(missing, v.name)
			}
		}
		if len(missing) > 0 {
			problems = append(problems, fmt.Sprintf("WhatsApp disabled: %s is \"true\" but the configuration is incomplete, missing: %s",
				ENV_WHATSAPP_ENABLED, strings.Join(missing, ", ")))
		}
		return problems
	}
	if flag != "" && flag != "false" {
		problems = append(problems, fmt.Sprintf("WhatsApp disabled: %s is %q, only the exact value \"true\" enables it", ENV_WHATSAPP_ENABLED, flag))
	}
	if conf.ApiToken != "" || conf.PhoneNumberID != "" {
		problems = append(problems, fmt.Sprintf("WhatsApp credentials are configured but ignored because %s is not \"true\"", ENV_WHATSAPP_ENABLED))
	}
	return problems
}
