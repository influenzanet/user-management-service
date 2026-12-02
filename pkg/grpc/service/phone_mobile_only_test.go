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

// With WHATSAPP_MOBILE_PHONES_ONLY=true every endpoint that takes a phone number refuses a number
// that is not mobile (fixed line, VoIP, toll-free, premium rate, ...) before it is stored or sent
// to Meta; mobile numbers go through as before.

func italianMobilesOnly() config.WhatsAppSettings {
	return config.NewWhatsAppSettings(config.WhatsAppConfig{
		Enabled:                  true,
		VerificationTemplateLang: "en",
		AllowedPhoneCountryCodes: []string{"+39"},
		MobilePhonesOnly:         true,
	})
}

func requirePhoneNotMobile(t *testing.T, err error) {
	t.Helper()
	if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != "phone not mobile" {
		t.Fatalf("unexpected answer: %v", err)
	}
}

func TestAddPhoneNumberMobileOnly(t *testing.T) {
	for i, tc := range []struct {
		input, want string
		mobile      bool
	}{
		{"+39 347 612 0950", "+393476120950", true},
		{"0039 351 612 0951", "+393516120951", true},
		{"+39 06 1234 5952", "", false}, // landline
		{"+39 55 1234 5953", "", false}, // VoIP
		{"+39 800 120 954", "", false},  // toll-free
		{"+39 899 120 955", "", false},  // premium rate
	} {
		t.Run(tc.input, func(t *testing.T) {
			mock := &countingWhatsAppClient{}
			s := newPhoneTestServer(mock)
			s.whatsApp = italianMobilesOnly()
			token := addRateLimitTestUser(t, fmt.Sprintf("mobile_only_add_%d@test.com", i), nil)

			err := addPhone(s, &token, tc.input)
			if !tc.mobile {
				requirePhoneNotMobile(t, err)
				if _, found := phoneOf(t, token.Id); found {
					t.Error("a number that is not mobile was stored")
				}
				if mock.count() != 0 {
					t.Error("a number that is not mobile reached Meta")
				}
				return
			}
			if err != nil {
				t.Fatalf("a mobile number was refused: %v", err)
			}
			if ci, found := phoneOf(t, token.Id); !found || ci.Phone != tc.want {
				t.Errorf("stored %+v, want %s", ci, tc.want)
			}
		})
	}
}

func TestAddPhoneNumberCountryIsCheckedBeforeType(t *testing.T) {
	// A foreign mobile is refused for its country, a foreign landline too: the country rule
	// answers first, so the participant is told what to change.
	for i, input := range []string{"+44 7911 123460", "+44 20 7946 0961"} {
		mock := &countingWhatsAppClient{}
		s := newPhoneTestServer(mock)
		s.whatsApp = italianMobilesOnly()
		token := addRateLimitTestUser(t, fmt.Sprintf("mobile_only_country_%d@test.com", i), nil)
		requirePhoneCountryNotAllowed(t, addPhone(s, &token, input))
	}
}

func TestEditPhoneNumberMobileOnly(t *testing.T) {
	mock := &countingWhatsAppClient{}
	s := newPhoneTestServer(mock)
	s.whatsApp = italianMobilesOnly()
	token := addRateLimitTestUser(t, "mobile_only_edit@test.com", nil)
	if err := addPhone(s, &token, "+39 347 612 0970"); err != nil {
		t.Fatal(err)
	}

	_, err := s.EditPhoneNumber(context.Background(), &api.PhoneMsg{Token: &token, NewPhone: "+39 55 1234 5971"})
	requirePhoneNotMobile(t, err)
	if ci, _ := phoneOf(t, token.Id); ci.Phone != "+393476120970" {
		t.Errorf("the number was changed to %q", ci.Phone)
	}
	if mock.recipients["+395512345971"] != 0 {
		t.Error("a number that is not mobile reached Meta")
	}
}

func TestSignupMobileOnly(t *testing.T) {
	s := newSignupTestServer(t)
	s.whatsApp = italianMobilesOnly()

	_, err := s.SignupWithEmail(context.Background(), signupReq("mobile_only_signup_landline@test.com", "+39 06 1234 5980"))
	requirePhoneNotMobile(t, err)
	if _, err := testUserDBService.GetUserByAccountID(testInstanceID, "mobile_only_signup_landline@test.com"); err == nil {
		t.Error("the account was created with a number that is not mobile")
	}
	if _, err := s.SignupWithEmail(context.Background(), signupReq("mobile_only_signup_mobile@test.com", "+39 347 612 0981")); err != nil {
		t.Fatalf("a mobile number was refused: %v", err)
	}
}
