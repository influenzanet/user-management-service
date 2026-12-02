package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestParsePhoneCountryCodes(t *testing.T) {
	for _, tc := range []struct {
		list string
		want []string
	}{
		{"", []string{}},
		{"  ", []string{}},
		{"+39", []string{"+39"}},
		{"39", []string{"+39"}},
		{" +39 , 41,+44 ", []string{"+39", "+41", "+44"}},
		{"+39,,+41,", []string{"+39", "+41"}},
		{"+39,39,+39", []string{"+39"}},
		{"+1,+351", []string{"+1", "+351"}},
	} {
		got, err := parsePhoneCountryCodes(tc.list)
		if err != nil {
			t.Errorf("parsePhoneCountryCodes(%q) error = %v", tc.list, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parsePhoneCountryCodes(%q) = %v, want %v", tc.list, got, tc.want)
		}
	}

	// A list that cannot be read is an error naming the variable and the entry, never a
	// partial list: guessing would open or close the phone endpoints to the wrong countries.
	for _, list := range []string{"IT", "+39,IT", "+", "++39", "+039", "0039", "-39", "+3 9", "+999", "+0", "+39;+41", "+39.5"} {
		got, err := parsePhoneCountryCodes(list)
		if err == nil {
			t.Errorf("parsePhoneCountryCodes(%q) = %v, want an error", list, got)
			continue
		}
		if !strings.Contains(err.Error(), ENV_WHATSAPP_ALLOWED_PHONE_COUNTRY_CODES) {
			t.Errorf("parsePhoneCountryCodes(%q) error does not name the variable: %v", list, err)
		}
	}
}

func TestPhoneCountryAllowed(t *testing.T) {
	italy := NewWhatsAppSettings(WhatsAppConfig{AllowedPhoneCountryCodes: []string{"+39"}})
	any := NewWhatsAppSettings(WhatsAppConfig{})

	for _, tc := range []struct {
		phone          string
		italy, anyOpen bool
	}{
		{"+393316221419", true, true},
		{"0039 331 622 1419", true, true},
		{"+39 06 1234 5678", true, true},
		{"+447911123456", false, true},
		{"+41 79 123 45 67", false, true},
		// a number that cannot be read has no country to allow
		{"3316221419", false, true},
	} {
		if got := italy.PhoneCountryAllowed("italy", tc.phone); got != tc.italy {
			t.Errorf("with +39 only, PhoneCountryAllowed(%q) = %v, want %v", tc.phone, got, tc.italy)
		}
		if got := any.PhoneCountryAllowed("italy", tc.phone); got != tc.anyOpen {
			t.Errorf("with no list, PhoneCountryAllowed(%q) = %v, want %v", tc.phone, got, tc.anyOpen)
		}
	}
	if (WhatsAppSettings{}).PhoneCountryAllowed("italy", "+447911123456") != true {
		t.Error("the zero WhatsAppSettings must accept every country")
	}
}

func TestAllowedPhoneCountryCodesIsACopy(t *testing.T) {
	settings := NewWhatsAppSettings(WhatsAppConfig{AllowedPhoneCountryCodes: []string{"+39"}})
	got := settings.AllowedPhoneCountryCodes("italy")
	if !reflect.DeepEqual(got, []string{"+39"}) {
		t.Fatalf("AllowedPhoneCountryCodes = %v", got)
	}
	got[0] = "+44"
	if settings.PhoneCountryAllowed("italy", "+447911123456") {
		t.Error("changing the returned list changed the settings")
	}
	if got := (WhatsAppSettings{}).AllowedPhoneCountryCodes("italy"); got == nil || len(got) != 0 {
		t.Errorf("no list: AllowedPhoneCountryCodes = %#v, want an empty, non-nil list", got)
	}
}

func TestPhoneCountryAllowedWithSeveralCountries(t *testing.T) {
	settings := NewWhatsAppSettings(WhatsAppConfig{AllowedPhoneCountryCodes: []string{"+39", "+41", "+1"}})
	for _, tc := range []struct {
		phone string
		want  bool
	}{
		{"+39 347 612 0900", true},  // Italy
		{"0041 79 123 45 67", true}, // Switzerland
		{"+1 650 253 0000", true},   // United States
		{"+1 242 357 1234", true},   // Bahamas: calling code +1, so allowed with it
		{"+1 416 555 0123", true},   // Canada: calling code +1
		{"+44 7911 123456", false},  // United Kingdom
		{"+351 912 345 678", false}, // Portugal: starts with 3, like +39, but is its own code
		{"+49 151 23456789", false}, // Germany
		{"+7 912 345 67 89", false}, // Russia
	} {
		if got := settings.PhoneCountryAllowed("italy", tc.phone); got != tc.want {
			t.Errorf("with +39,+41,+1, PhoneCountryAllowed(%q) = %v, want %v", tc.phone, got, tc.want)
		}
	}
}

func TestParseMobilePhonesOnly(t *testing.T) {
	for value, want := range map[string]bool{"": false, "false": false, "true": true, " true ": true} {
		got, err := parseMobilePhonesOnly(value)
		if err != nil || got != want {
			t.Errorf("parseMobilePhonesOnly(%q) = %v, %v; want %v, nil", value, got, err, want)
		}
	}
	// A value that is not exactly true or false must not silently leave the rule off.
	for _, value := range []string{"True", "TRUE", "yes", "1", "on", "mobile"} {
		if _, err := parseMobilePhonesOnly(value); err == nil || !strings.Contains(err.Error(), ENV_WHATSAPP_MOBILE_PHONES_ONLY) {
			t.Errorf("parseMobilePhonesOnly(%q) error = %v, want an error naming the variable", value, err)
		}
	}
}

func TestPhoneTypeAllowed(t *testing.T) {
	mobileOnly := NewWhatsAppSettings(WhatsAppConfig{MobilePhonesOnly: true})
	any := NewWhatsAppSettings(WhatsAppConfig{})
	for _, tc := range []struct {
		phone  string
		mobile bool
	}{
		{"+393476120900", true},
		{"+16502530000", true},
		{"+390612345678", false},
		{"+395512345678", false},
		{"+39800123456", false},
	} {
		if got := mobileOnly.PhoneTypeAllowed("italy", tc.phone); got != tc.mobile {
			t.Errorf("mobile only: PhoneTypeAllowed(%q) = %v, want %v", tc.phone, got, tc.mobile)
		}
		if !any.PhoneTypeAllowed("italy", tc.phone) {
			t.Errorf("rule off: PhoneTypeAllowed(%q) = false, want true", tc.phone)
		}
	}
	if !mobileOnly.MobilePhonesOnly("italy") || any.MobilePhonesOnly("italy") {
		t.Error("MobilePhonesOnly does not report the configuration")
	}
}
