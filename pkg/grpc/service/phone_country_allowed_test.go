package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/influenzanet/user-management-service/internal/config"
	"github.com/influenzanet/user-management-service/pkg/api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// With WHATSAPP_ALLOWED_PHONE_COUNTRY_CODES set, every endpoint that takes a phone number
// refuses a number of another country before it is stored or sent to Meta, and the numbers of
// an allowed country go through as before.

func italyOnly() config.WhatsAppSettings {
	return config.NewWhatsAppSettings(config.WhatsAppConfig{
		Enabled:                  true,
		VerificationTemplateLang: "en",
		AllowedPhoneCountryCodes: []string{"+39"},
	})
}

func requirePhoneCountryNotAllowed(t *testing.T, err error) {
	t.Helper()
	if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != "phone country not allowed" {
		t.Fatalf("unexpected answer: %v", err)
	}
}

func TestAddPhoneNumberRefusesCountriesNotAllowed(t *testing.T) {
	for i, input := range []string{"+44 7911 123456", "0041 79 123 45 67", "+49 151 23456789"} {
		t.Run(input, func(t *testing.T) {
			mock := &countingWhatsAppClient{}
			s := newPhoneTestServer(mock)
			s.whatsApp = italyOnly()
			token := addRateLimitTestUser(t, fmt.Sprintf("country_add_%d@test.com", i), nil)

			requirePhoneCountryNotAllowed(t, addPhone(s, &token, input))
			if _, found := phoneOf(t, token.Id); found {
				t.Error("a number of a country not allowed was stored")
			}
			if mock.count() != 0 {
				t.Error("a number of a country not allowed reached Meta")
			}
		})
	}

	t.Run("allowed country", func(t *testing.T) {
		mock := &countingWhatsAppClient{}
		s := newPhoneTestServer(mock)
		s.whatsApp = italyOnly()
		token := addRateLimitTestUser(t, "country_add_it@test.com", nil)

		if err := addPhone(s, &token, "0039 347 612 0900"); err != nil {
			t.Fatalf("unexpected error: %s", err.Error())
		}
		if ci, found := phoneOf(t, token.Id); !found || ci.Phone != "+393476120900" {
			t.Errorf("stored %+v, want +393476120900", ci)
		}
		if mock.recipients["+393476120900"] != 1 {
			t.Errorf("the code was sent to %v", mock.recipients)
		}
	})
}

func TestEditPhoneNumberRefusesCountriesNotAllowed(t *testing.T) {
	mock := &countingWhatsAppClient{}
	s := newPhoneTestServer(mock)
	s.whatsApp = italyOnly()
	token := addRateLimitTestUser(t, "country_edit@test.com", nil)
	if err := addPhone(s, &token, "+39 347 612 0910"); err != nil {
		t.Fatal(err)
	}

	_, err := s.EditPhoneNumber(context.Background(), &api.PhoneMsg{Token: &token, NewPhone: "+44 7911 123457"})
	requirePhoneCountryNotAllowed(t, err)
	if ci, _ := phoneOf(t, token.Id); ci.Phone != "+393476120910" {
		t.Errorf("the number was changed to %q", ci.Phone)
	}
	if mock.recipients["+447911123457"] != 0 {
		t.Error("a number of a country not allowed reached Meta")
	}

	if _, err := s.EditPhoneNumber(context.Background(), &api.PhoneMsg{Token: &token, NewPhone: "+39 347 612 0911"}); err != nil {
		t.Fatalf("an allowed number was refused: %v", err)
	}
	if ci, _ := phoneOf(t, token.Id); ci.Phone != "+393476120911" {
		t.Errorf("stored %q, want +393476120911", ci.Phone)
	}
}

func TestSignupRefusesPhoneCountriesNotAllowed(t *testing.T) {
	s := newSignupTestServer(t)
	s.whatsApp = italyOnly()

	_, err := s.SignupWithEmail(context.Background(), signupReq("country_signup_uk@test.com", "+44 7911 123458"))
	requirePhoneCountryNotAllowed(t, err)
	if _, err := testUserDBService.GetUserByAccountID(testInstanceID, "country_signup_uk@test.com"); err == nil {
		t.Error("the account was created with a number of a country not allowed")
	}

	if _, err := s.SignupWithEmail(context.Background(), signupReq("country_signup_it@test.com", "+39 347 612 0920")); err != nil {
		t.Fatalf("an allowed number was refused: %v", err)
	}
}

func italyAndSwitzerland() config.WhatsAppSettings {
	return config.NewWhatsAppSettings(config.WhatsAppConfig{
		Enabled:                  true,
		VerificationTemplateLang: "en",
		AllowedPhoneCountryCodes: []string{"+39", "+41"},
	})
}

func TestAddPhoneNumberWithSeveralAllowedCountries(t *testing.T) {
	for i, tc := range []struct {
		input, want string
		allowed     bool
	}{
		{"+39 347 612 0930", "+393476120930", true},
		{"0041 79 123 45 31", "+41791234531", true},
		{"+44 7911 123432", "", false},
		{"+351 912 345 633", "", false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			mock := &countingWhatsAppClient{}
			s := newPhoneTestServer(mock)
			s.whatsApp = italyAndSwitzerland()
			token := addRateLimitTestUser(t, fmt.Sprintf("country_multi_add_%d@test.com", i), nil)

			err := addPhone(s, &token, tc.input)
			if !tc.allowed {
				requirePhoneCountryNotAllowed(t, err)
				if mock.count() != 0 {
					t.Error("a number of a country not allowed reached Meta")
				}
				return
			}
			if err != nil {
				t.Fatalf("an allowed number was refused: %v", err)
			}
			if ci, found := phoneOf(t, token.Id); !found || ci.Phone != tc.want {
				t.Errorf("stored %+v, want %s", ci, tc.want)
			}
			if mock.recipients[tc.want] != 1 {
				t.Errorf("the code was sent to %v, want %s", mock.recipients, tc.want)
			}
		})
	}
}

func TestSignupWithSeveralAllowedCountries(t *testing.T) {
	s := newSignupTestServer(t)
	s.whatsApp = italyAndSwitzerland()

	if _, err := s.SignupWithEmail(context.Background(), signupReq("country_multi_signup_ch@test.com", "+41 79 123 45 40")); err != nil {
		t.Fatalf("a Swiss number was refused: %v", err)
	}
	if _, err := s.SignupWithEmail(context.Background(), signupReq("country_multi_signup_it@test.com", "+39 347 612 0941")); err != nil {
		t.Fatalf("an Italian number was refused: %v", err)
	}
	_, err := s.SignupWithEmail(context.Background(), signupReq("country_multi_signup_de@test.com", "+49 151 23456742"))
	requirePhoneCountryNotAllowed(t, err)
}
