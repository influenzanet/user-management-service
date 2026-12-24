package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	api_types "github.com/influenzanet/go-utils/pkg/api_types"
	loggingAPI "github.com/influenzanet/logging-service/pkg/api"
	"github.com/influenzanet/user-management-service/internal/config"
	"github.com/influenzanet/user-management-service/pkg/api"
	httpClients "github.com/influenzanet/user-management-service/pkg/http/clients"
	"github.com/influenzanet/user-management-service/pkg/models"
	"github.com/influenzanet/user-management-service/pkg/pwhash"
	loggingMock "github.com/influenzanet/user-management-service/test/mocks/logging_service"
	messageMock "github.com/influenzanet/user-management-service/test/mocks/messaging_service"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGetUserEndpoint(t *testing.T) {
	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
	}

	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "get_user_1@test.com",
			},
		},
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "get_user_2@test.com",
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		resp, err := s.GetUser(context.Background(), nil)
		if err == nil {
			t.Errorf("or response: %s", resp)
			return
		}
		if status.Convert(err).Message() != "missing argument" {
			t.Errorf("wrong error: %s", err.Error())
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.UserReference{}
		resp, err := s.GetUser(context.Background(), req)
		if err == nil {
			t.Errorf("or response: %s", resp)
			return
		}
		if status.Convert(err).Message() != "missing argument" {
			t.Errorf("wrong error: %s", err.Error())
		}
	})

	t.Run("with wrong user id", func(t *testing.T) {
		req := &api.UserReference{
			Token: &api_types.TokenInfos{
				Id:         testUsers[0].ID.Hex() + "w",
				InstanceId: testInstanceID,
			},
			UserId: testUsers[0].ID.Hex() + "w",
		}

		resp, err := s.GetUser(context.Background(), req)
		if err == nil {
			t.Errorf("or response: %s", resp)
			return
		}
		if status.Convert(err).Message() != "not found" {
			t.Errorf("wrong error: %s", err.Error())
		}
	})

	t.Run("with other user id", func(t *testing.T) {
		req := &api.UserReference{
			Token: &api_types.TokenInfos{
				Id:         testUsers[0].ID.Hex(),
				InstanceId: testInstanceID,
			},
			UserId: testUsers[1].ID.Hex(),
		}

		resp, err := s.GetUser(context.Background(), req)
		if err == nil {
			t.Errorf("or response: %s", resp)
			return
		}
		if status.Convert(err).Message() != "not authorized" {
			t.Errorf("wrong error: %s", err.Error())
		}
	})

	t.Run("with own user id", func(t *testing.T) {
		req := &api.UserReference{
			Token: &api_types.TokenInfos{
				Id:         testUsers[1].ID.Hex(),
				InstanceId: testInstanceID,
			},
			UserId: testUsers[1].ID.Hex(),
		}

		resp, err := s.GetUser(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if testUsers[1].Account.AccountID != resp.Account.AccountId {
			t.Errorf("wrong response: %s", resp)
		}
	})
}

func TestChangePasswordEndpoint(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()
	mockMessagingClient := messageMock.NewMockMessagingServiceApiClient(mockCtrl)
	mockLoggingClient := loggingMock.NewMockLoggingServiceApiClient(mockCtrl)

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		instanceIDs:     []string{testInstanceID},
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		clients: &models.APIClients{
			MessagingService: mockMessagingClient,
			LoggingService:   mockLoggingClient,
		},
	}

	oldPassword := "SuperSecurePassword123!§$"
	newPassword := "NewSuperSecurePassword123!§$"

	hashedOldPassword, _ := pwhash.HashPassword(oldPassword)

	// Create Test User
	testUser := models.User{
		Account: models.Account{
			Type:      "email",
			AccountID: "test-password-change@test.com",
			Password:  hashedOldPassword,
		},
		Roles: []string{"PARTICIPANT"},
		Profiles: []models.Profile{
			{ID: primitive.NewObjectID()},
		},
	}

	id, err := testUserDBService.AddUser(testInstanceID, testUser)
	if err != nil {
		t.Errorf("error creating users for testing pw change")
		return
	}
	testUser.ID, err = primitive.ObjectIDFromHex(id)
	if err != nil {
		t.Errorf("error converting id")
		return
	}

	t.Run("without payload", func(t *testing.T) {
		resp, err := s.ChangePassword(context.Background(), nil)
		st, ok := status.FromError(err)
		if !ok || st == nil || st.Message() != "missing argument" || resp != nil {
			t.Errorf("wrong error: %s", err.Error())
			t.Errorf("or response: %s", resp)
		}
	})

	t.Run("without auth fields", func(t *testing.T) {
		req := &api.PasswordChangeMsg{}
		resp, err := s.ChangePassword(context.Background(), req)
		st, ok := status.FromError(err)
		if !ok || st == nil || st.Message() != "missing argument" || resp != nil {
			t.Errorf("wrong error: %s", err.Error())
			t.Errorf("or response: %s", resp)
		}
	})

	t.Run("with wrong user id", func(t *testing.T) {
		req := &api.PasswordChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         "wrong-id",
				InstanceId: testInstanceID,
			},
			OldPassword: oldPassword,
			NewPassword: newPassword,
		}

		resp, err := s.ChangePassword(context.Background(), req)
		st, ok := status.FromError(err)
		if !ok || st == nil || st.Message() != "invalid user and/or password" || resp != nil {
			t.Errorf("wrong error: %s", err.Error())
			t.Errorf("or response: %s", resp)
		}
	})

	t.Run("with wrong old password", func(t *testing.T) {
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.PasswordChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         id,
				InstanceId: testInstanceID,
			},
			OldPassword: oldPassword + "wrong",
			NewPassword: newPassword,
		}

		resp, err := s.ChangePassword(context.Background(), req)
		st, ok := status.FromError(err)
		if !ok || st == nil || st.Message() != "invalid user and/or password" || resp != nil {
			t.Errorf("wrong error: %s", err.Error())
			t.Errorf("or response: %s", resp)
		}
	})

	t.Run("with too weak new password", func(t *testing.T) {
		req := &api.PasswordChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         id,
				InstanceId: testInstanceID,
			},
			OldPassword: oldPassword,
			NewPassword: "short",
		}

		resp, err := s.ChangePassword(context.Background(), req)
		st, ok := status.FromError(err)
		if !ok || st == nil || st.Message() != "new password too weak" || resp != nil {
			t.Errorf("wrong error: %s", st.Message())
			t.Errorf("or response: %s", resp)
		}
	})

	t.Run("with valid data and new password", func(t *testing.T) {
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Times(2).Return(nil, nil)

		mockMessagingClient.EXPECT().SendInstantEmail(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.PasswordChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         id,
				InstanceId: testInstanceID,
			},
			OldPassword: oldPassword,
			NewPassword: newPassword,
		}

		resp, err := s.ChangePassword(context.Background(), req)
		if err != nil || resp == nil {
			st, _ := status.FromError(err)
			t.Errorf("unexpected error: %s", st.Message())
			t.Errorf("or missing response: %s", resp)
		}

		// Check login with new credentials:
		req2 := &api.LoginWithEmailMsg{
			Email:      testUser.Account.AccountID,
			Password:   newPassword,
			InstanceId: testInstanceID,
		}

		resp2, err := s.LoginWithEmail(context.Background(), req2)

		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if resp2 == nil || resp2.Token == nil || len(resp2.Token.AccessToken) < 3 || len(resp2.Token.RefreshToken) < 1 {
			t.Errorf("unexpected response: %s", resp2)
			return
		}
	})
}

func TestChangeAccountIDEmailEndpoint(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()
	mockMessagingClient := messageMock.NewMockMessagingServiceApiClient(mockCtrl)
	mockLoggingClient := loggingMock.NewMockLoggingServiceApiClient(mockCtrl)

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		clients: &models.APIClients{
			MessagingService: mockMessagingClient,
			LoggingService:   mockLoggingClient,
		},
	}

	testPw := "test234-TESt??"
	hashPw, _ := pwhash.HashPassword(testPw)
	oldEmailContantID := primitive.NewObjectID()
	// Create Test User
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:               "email",
				AccountID:          "change_account_id_0@test.com",
				AccountConfirmedAt: 1231239192,
				Password:           hashPw,
			},
			Profiles: []models.Profile{
				{ID: primitive.NewObjectID(), Alias: "test"},
			},
		},
		{
			Account: models.Account{
				Type:               "email",
				AccountID:          "change_account_id_1@test.com",
				AccountConfirmedAt: 1231239192,
				Password:           hashPw,
			},
			Profiles: []models.Profile{
				{ID: primitive.NewObjectID(), Alias: "test"},
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          oldEmailContantID,
					Type:        "email",
					Email:       "change_account_id_1@test.com",
					ConfirmedAt: 1231239192,
				},
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "change_account_id_1_new@test.com",
					ConfirmedAt: 1231239192,
				},
			},
			ContactPreferences: models.ContactPreferences{
				SendNewsletterTo: []string{oldEmailContantID.Hex()},
			},
		},
		{
			Account: models.Account{
				Type:               "email",
				AccountID:          "change_account_id_2@test.com",
				Password:           hashPw,
				AccountConfirmedAt: 0,
			},
			Profiles: []models.Profile{
				{ID: primitive.NewObjectID(), Alias: "test"},
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "change_account_id_2@test.com",
					ConfirmedAt: 0,
				},
			},
		},
		{
			Account: models.Account{
				Type:               "email",
				AccountID:          "change_account_id_3@test.com",
				Password:           hashPw,
				AccountConfirmedAt: 123123123,
			},
			Profiles: []models.Profile{
				{ID: primitive.NewObjectID(), Alias: "test"},
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "change_account_id_3@test.com",
					ConfirmedAt: 123123123,
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.ChangeAccountIDEmail(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.EmailChangeMsg{}
		_, err := s.ChangeAccountIDEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with wrong password", func(t *testing.T) {
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)
		req := &api.EmailChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         testUsers[1].ID.Hex(),
				InstanceId: testInstanceID,
			},
			NewEmail: testUsers[0].Account.AccountID,
			Password: "worng",
		}
		_, err := s.ChangeAccountIDEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "action failed")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("try to update to an already existing email", func(t *testing.T) {
		req := &api.EmailChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         testUsers[1].ID.Hex(),
				InstanceId: testInstanceID,
			},
			NewEmail: testUsers[0].Account.AccountID,
			Password: testPw,
		}
		_, err := s.ChangeAccountIDEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "action failed")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("for confirmed new email", func(t *testing.T) {
		mockMessagingClient.EXPECT().SendInstantEmail(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.EmailChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         testUsers[1].ID.Hex(),
				InstanceId: testInstanceID,
			},
			NewEmail: testUsers[1].ContactInfos[1].Email,
			Password: testPw,
		}

		resp, err := s.ChangeAccountIDEmail(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if resp.Account.AccountId != testUsers[1].ContactInfos[1].Email {
			t.Errorf("unexpected accountID: %s", resp.Account.AccountId)
			return
		}
		if resp.Account.AccountConfirmedAt <= 0 {
			t.Errorf("unexpected AccountConfirmedAt: %d", resp.Account.AccountConfirmedAt)
			return
		}
		if resp.ContactPreferences.SendNewsletterTo[0] != testUsers[1].ContactInfos[1].ID.Hex() {
			t.Errorf("unexpected contactPreferences: %s", resp)
			return
		}
	})

	t.Run("for not confirmed old email", func(t *testing.T) {
		mockMessagingClient.EXPECT().SendInstantEmail(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.EmailChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         testUsers[2].ID.Hex(),
				InstanceId: testInstanceID,
			},
			NewEmail: "newemail@test.com",
			Password: testPw,
		}
		resp, err := s.ChangeAccountIDEmail(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if resp.Account.AccountId != req.NewEmail {
			t.Errorf("unexpected accountID: %s", resp.Account.AccountId)
			return
		}
		if resp.Account.AccountConfirmedAt > 0 {
			t.Errorf("unexpected AccountConfirmedAt: %d", resp.Account.AccountConfirmedAt)
			return
		}
	})

	t.Run("for confirmed old email", func(t *testing.T) {
		mockMessagingClient.EXPECT().SendInstantEmail(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil).Times(2)
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.EmailChangeMsg{
			Token: &api_types.TokenInfos{
				Id:         testUsers[3].ID.Hex(),
				InstanceId: testInstanceID,
			},
			NewEmail: "newemail2@test.com",
			Password: testPw,
		}
		resp, err := s.ChangeAccountIDEmail(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if resp.Account.AccountId != req.NewEmail {
			t.Errorf("unexpected accountID: %s", resp.Account.AccountId)
			return
		}
		if resp.Account.AccountConfirmedAt > 0 {
			t.Errorf("unexpected AccountConfirmedAt: %d", resp.Account.AccountConfirmedAt)
			return
		}
	})
}

func TestDeleteAccountEndpoint(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()
	mockMessagingClient := messageMock.NewMockMessagingServiceApiClient(mockCtrl)
	mockLoggingClient := loggingMock.NewMockLoggingServiceApiClient(mockCtrl)

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		clients: &models.APIClients{
			MessagingService: mockMessagingClient,
			LoggingService:   mockLoggingClient,
		},
	}

	// Create Test User
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "delete_user_1@test.com",
			},
		},
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "delete_user_2@test.com",
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		resp, err := s.DeleteAccount(context.Background(), nil)
		if err == nil {
			t.Error("should return error")
			return
		}
		if status.Convert(err).Message() != "missing argument" || resp != nil {
			t.Errorf("wrong error: %s", err.Error())
			t.Errorf("or response: %s", resp)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.UserReference{}
		_, err := s.DeleteAccount(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with other user", func(t *testing.T) {
		req := &api.UserReference{
			Token: &api_types.TokenInfos{
				Id:         testUsers[0].ID.Hex(),
				InstanceId: testInstanceID,
			},
			UserId: testUsers[1].ID.Hex(),
		}

		resp, err := s.DeleteAccount(context.Background(), req)
		if err == nil {
			t.Error("should return error")
			return
		}
		if status.Convert(err).Message() != "not authorized" || resp != nil {
			t.Errorf("wrong error: %s", err.Error())
			t.Errorf("or response: %s", resp)
		}
	})

	t.Run("with same user", func(t *testing.T) {
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		mockMessagingClient.EXPECT().SendInstantEmail(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.UserReference{
			Token: &api_types.TokenInfos{
				Id:         testUsers[0].ID.Hex(),
				InstanceId: testInstanceID,
			},
			UserId: testUsers[0].ID.Hex(),
		}
		_, err := s.DeleteAccount(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		_, err = testUserDBService.GetUserByID(testInstanceID, testUsers[0].ID.Hex())
		if err == nil {
			t.Error("user should not exist")
		}
	})
}

func TestChangePreferredLanguageEndpoint(t *testing.T) {
	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
	}
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:              "email",
				AccountID:         "test_for_change_preferred_lang@test.com",
				PreferredLanguage: "de",
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.ChangePreferredLanguage(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.LanguageChangeMsg{}
		_, err := s.ChangePreferredLanguage(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}

	t.Run("with normal payload", func(t *testing.T) {
		req := &api.LanguageChangeMsg{
			Token:        &token,
			LanguageCode: "fr",
		}
		resp, err := s.ChangePreferredLanguage(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if resp.Account.PreferredLanguage != "fr" {
			t.Errorf("unexpected language code: %s", resp.Account.PreferredLanguage)
		}
	})
}

func TestSaveProfileEndpoint(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()
	mockLoggingClient := loggingMock.NewMockLoggingServiceApiClient(mockCtrl)

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		clients: &models.APIClients{
			LoggingService: mockLoggingClient,
		},
	}
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_for_save_profile@test.com",
			},
			Profiles: []models.Profile{
				{
					ID:    primitive.NewObjectID(),
					Alias: "main",
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.SaveProfile(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}

	t.Run("with add profile", func(t *testing.T) {
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.ProfileRequest{
			Token: &token,
			Profile: &api.Profile{
				Alias: "new test",
			},
		}
		resp, err := s.SaveProfile(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if len(resp.Profiles) != 2 || resp.Profiles[1].Alias != "new test" {
			t.Errorf("unexpected response code: %s", resp)
		}
	})

	t.Run("with update profile", func(t *testing.T) {
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.ProfileRequest{
			Token: &token,
			Profile: &api.Profile{
				Id:    testUsers[0].Profiles[0].ID.Hex(),
				Alias: "renamed",
			},
		}
		resp, err := s.SaveProfile(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if len(resp.Profiles) != 2 || resp.Profiles[0].Alias != "renamed" {
			t.Errorf("unexpected response code: %s", resp)
		}
	})
}

func TestRemoveProfileEndpoint(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()
	mockLoggingClient := loggingMock.NewMockLoggingServiceApiClient(mockCtrl)

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		clients: &models.APIClients{
			LoggingService: mockLoggingClient,
		},
	}
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_for_remove_profile@test.com",
			},
			Profiles: []models.Profile{
				{
					ID:    primitive.NewObjectID(),
					Alias: "main",
				},
				{
					ID:    primitive.NewObjectID(),
					Alias: "new1",
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.RemoveProfile(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.ProfileRequest{}
		_, err := s.RemoveProfile(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}
	t.Run("with wrong id", func(t *testing.T) {
		req := &api.ProfileRequest{
			Token: &token,
			Profile: &api.Profile{
				Id: "wrong id",
			},
		}
		_, err := s.RemoveProfile(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "profile with given ID not found")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with correct id", func(t *testing.T) {
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.ProfileRequest{
			Token: &token,
			Profile: &api.Profile{
				Id: testUsers[0].Profiles[0].ID.Hex(),
			},
		}
		resp, err := s.RemoveProfile(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if len(resp.Profiles) != 1 || resp.Profiles[0].Alias == "main" {
			t.Errorf("wrong response: %s", resp)
		}
	})

	t.Run("last one", func(t *testing.T) {
		req := &api.ProfileRequest{
			Token: &token,
			Profile: &api.Profile{
				Id: testUsers[0].Profiles[1].ID.Hex(),
			},
		}
		_, err := s.RemoveProfile(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "can't delete last profile")
		if !ok {
			t.Error(msg)
		}
	})
}

func TestUpdateContactPreferencesEndpoint(t *testing.T) {
	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
	}
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_for_update_contact_prefs@test.com",
			},
			ContactPreferences: models.ContactPreferences{
				SubscribedToNewsletter: true,
				SendNewsletterTo:       []string{"addr_id_1", "addr_id_2"},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.UpdateContactPreferences(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.ContactPreferencesMsg{}
		_, err := s.UpdateContactPreferences(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}

	t.Run("update address list and subscription", func(t *testing.T) {
		req := &api.ContactPreferencesMsg{
			Token: &token,
			ContactPreferences: &api.ContactPreferences{
				SubscribedToNewsletter: false,
				SendNewsletterTo:       []string{"only_here_id"},
				PreferredChannels:      []string{models.ChannelEmail},
			},
		}
		resp, err := s.UpdateContactPreferences(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if len(resp.ContactPreferences.SendNewsletterTo) != 1 || resp.ContactPreferences.SubscribedToNewsletter {
			t.Errorf("wrong response: %s", resp)
		}
	})
}

// The notification channels say how a message is delivered, not whether the user wants it:
// wanting or not is what SubscribedToWeekly and SubscribedToNewsletter express. A channel list
// therefore cannot be empty, cannot name a transport the platform does not have, and cannot
// name whatsapp for a user with no verified phone to receive it on.
func TestUpdateContactPreferencesChannelRules(t *testing.T) {
	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals:       models.Intervals{TokenExpiryInterval: time.Second * 2},
		whatsApp:        config.NewWhatsAppSettings(config.WhatsAppConfig{Enabled: true}),
	}

	newPrefsUser := func(t *testing.T, accountID string, phoneConfirmedAt int64) *api_types.TokenInfos {
		t.Helper()
		users, err := addTestUsers([]models.User{
			{
				Account: models.Account{Type: "email", AccountID: accountID},
				ContactInfos: []models.ContactInfo{
					{ID: primitive.NewObjectID(), Type: models.ContactTypeEmail, Email: accountID, ConfirmedAt: time.Now().Unix()},
					{ID: primitive.NewObjectID(), Type: models.ContactTypePhone, Phone: "+393230000501", ConfirmedAt: phoneConfirmedAt},
				},
			},
		})
		if err != nil {
			t.Fatalf("failed to create test user: %s", err.Error())
		}
		return &api_types.TokenInfos{Id: users[0].ID.Hex(), InstanceId: testInstanceID}
	}

	update := func(token *api_types.TokenInfos, channels []string) (*api.User, error) {
		return s.UpdateContactPreferences(context.Background(), &api.ContactPreferencesMsg{
			Token: token,
			ContactPreferences: &api.ContactPreferences{
				SubscribedToWeekly: true,
				PreferredChannels:  channels,
			},
		})
	}

	t.Run("whatsapp is refused without a verified phone", func(t *testing.T) {
		token := newPrefsUser(t, "prefs_no_phone@test.com", 0)
		_, err := update(token, []string{models.ChannelEmail, models.ChannelWhatsApp})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", err)
		}
		user, _ := testUserDBService.GetUserByID(testInstanceID, token.Id)
		if len(user.ContactPreferences.PreferredChannels) != 0 {
			t.Errorf("a refused request must not be persisted: %v", user.ContactPreferences.PreferredChannels)
		}
	})

	t.Run("whatsapp is accepted with a verified phone", func(t *testing.T) {
		token := newPrefsUser(t, "prefs_with_phone@test.com", time.Now().Unix())
		resp, err := update(token, []string{models.ChannelEmail, models.ChannelWhatsApp})
		if err != nil {
			t.Fatalf("unexpected error: %s", err.Error())
		}
		if len(resp.ContactPreferences.PreferredChannels) != 2 {
			t.Errorf("expected both channels, got %v", resp.ContactPreferences.PreferredChannels)
		}
	})

	t.Run("an unknown channel is refused", func(t *testing.T) {
		token := newPrefsUser(t, "prefs_unknown_channel@test.com", time.Now().Unix())
		_, err := update(token, []string{models.ChannelEmail, "telegram"})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("an empty list is accepted as no channel, with the other preferences", func(t *testing.T) {
		token := newPrefsUser(t, "prefs_empty_list@test.com", time.Now().Unix())
		resp, err := update(token, []string{})
		if err != nil {
			t.Fatalf("unexpected error: %s", err.Error())
		}
		if len(resp.ContactPreferences.PreferredChannels) != 0 || !resp.ContactPreferences.SubscribedToWeekly {
			t.Errorf("expected no channel and the weekly subscription, got %+v", resp.ContactPreferences)
		}
		user, _ := testUserDBService.GetUserByID(testInstanceID, token.Id)
		if got := user.ContactPreferences.PreferredChannels; got == nil || len(got) != 0 {
			t.Errorf("expected an empty list stored, got %#v", got)
		}
	})

	t.Run("the other preferences are passed through untouched", func(t *testing.T) {
		token := newPrefsUser(t, "prefs_passthrough@test.com", time.Now().Unix())
		resp, err := update(token, []string{models.ChannelEmail})
		if err != nil {
			t.Fatalf("unexpected error: %s", err.Error())
		}
		if !resp.ContactPreferences.SubscribedToWeekly {
			t.Errorf("subscription flags must not be touched by the channel rules: %+v", resp.ContactPreferences)
		}
	})
}

func TestUseUnsubscribeTokenEndpoint(t *testing.T) {
	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
	}
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_unsubscribe_for_newletter@test.com",
			},
			ContactPreferences: models.ContactPreferences{
				SubscribedToNewsletter: true,
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "test_unsubscribe_for_newletter@test.com",
					ConfirmedAt: time.Now().Unix(),
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	unsubscribeTokenInfos := models.TempToken{
		InstanceID: testInstanceID,
		UserID:     testUsers[0].ID.Hex(),
		Purpose:    "unsubscribe-newsletter",
		Expiration: time.Now().Unix() + 5000000,
	}
	unsubscribeToken, err := s.globalDBService.AddTempToken(unsubscribeTokenInfos)
	if err != nil {
		t.Errorf("failed to create test token: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.UseUnsubscribeToken(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.TempToken{}
		_, err := s.UseUnsubscribeToken(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with wrong token", func(t *testing.T) {
		req := &api.TempToken{
			Token: "wrong",
		}
		_, err := s.UseUnsubscribeToken(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "wrong token")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with valid token", func(t *testing.T) {
		req := &api.TempToken{
			Token: unsubscribeToken,
		}
		_, err := s.UseUnsubscribeToken(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
			return
		}

		user, err := s.userDBservice.GetUserByID(testInstanceID, testUsers[0].ID.Hex())
		if err != nil {
			t.Errorf("unexpected token: %v", err)
			return
		}
		if user.ContactPreferences.SubscribedToNewsletter {
			t.Error("should be unsubscribed")
		}
	})
}

func TestAddEmailEndpoint(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()
	mockMessagingClient := messageMock.NewMockMessagingServiceApiClient(mockCtrl)

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		clients: &models.APIClients{
			MessagingService: mockMessagingClient,
		},
	}
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_for_add_email@test.com",
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "test_for_add_email@test.com",
					ConfirmedAt: time.Now().Unix(),
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.AddEmail(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.ContactInfoMsg{}
		_, err := s.AddEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}

	t.Run("with wrong type", func(t *testing.T) {
		req := &api.ContactInfoMsg{
			Token: &token,
			ContactInfo: &api.ContactInfo{
				Type:    "phone",
				Address: &api.ContactInfo_Email{Email: "new_email@test.com"},
			},
		}
		_, err := s.AddEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "wrong contact type")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("add email", func(t *testing.T) {
		mockMessagingClient.EXPECT().SendInstantEmail(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		req := &api.ContactInfoMsg{
			Token: &token,
			ContactInfo: &api.ContactInfo{
				Type:    "email",
				Address: &api.ContactInfo_Email{Email: "new_email@test.com"},
			},
		}
		resp, err := s.AddEmail(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if len(resp.ContactInfos) != 2 || len(resp.ContactInfos[1].Id) < 1 {
			t.Errorf("number of contacts: %d", len(resp.ContactInfos))
			t.Errorf("wrong response: %s", resp)
		}
	})
}

func TestRemoveEmailEndpoint(t *testing.T) {
	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
	}
	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_for_remove_email@test.com",
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "test_for_remove_email@test.com",
					ConfirmedAt: time.Now().Unix(),
				},
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "test_for_remove_email1@test.com",
					ConfirmedAt: time.Now().Unix(),
				}, {
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "test_for_remove_email2@test.com",
					ConfirmedAt: time.Now().Unix(),
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	t.Run("without payload", func(t *testing.T) {
		_, err := s.RemoveEmail(context.Background(), nil)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with empty payload", func(t *testing.T) {
		req := &api.ContactInfoMsg{}
		_, err := s.RemoveEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "missing argument")
		if !ok {
			t.Error(msg)
		}
	})

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}

	t.Run("with wrong id", func(t *testing.T) {
		req := &api.ContactInfoMsg{
			Token: &token,
			ContactInfo: &api.ContactInfo{
				Id: "wrong_id",
			},
		}
		_, err := s.RemoveEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "contact not found")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("try remove main address", func(t *testing.T) {
		req := &api.ContactInfoMsg{
			Token: &token,
			ContactInfo: &api.ContactInfo{
				Id: testUsers[0].ContactInfos[0].ID.Hex(),
			},
		}
		_, err := s.RemoveEmail(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "cannot remove main address")
		if !ok {
			t.Error(msg)
		}
	})

	t.Run("with existing id", func(t *testing.T) {
		req := &api.ContactInfoMsg{
			Token: &token,
			ContactInfo: &api.ContactInfo{
				Id: testUsers[0].ContactInfos[1].ID.Hex(),
			},
		}
		resp, err := s.RemoveEmail(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if len(resp.ContactInfos) != 2 || resp.ContactInfos[1].Id != testUsers[0].ContactInfos[2].ID.Hex() {
			t.Errorf("wrong response: %s", resp)
		}
	})
}

func TestPhoneVerificationRateLimit(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()
	mockMessagingClient := messageMock.NewMockMessagingServiceApiClient(mockCtrl)
	mockLoggingClient := loggingMock.NewMockLoggingServiceApiClient(mockCtrl)

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		instanceIDs:     []string{testInstanceID},
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		clients: &models.APIClients{
			MessagingService: mockMessagingClient,
			LoggingService:   mockLoggingClient,
		},
		newUserCountLimit: 100,
		whatsApp: config.NewWhatsAppSettings(config.WhatsAppConfig{
			Enabled:                  true,
			VerificationTemplateLang: "en",
		}),
	}

	signupReq := &api.SignupWithEmailMsg{
		Email:             "test-phone-rate-limit@test.com",
		Password:          "SuperSecurePassword123!§$",
		InstanceId:        testInstanceID,
		PreferredLanguage: "en",
	}

	var testUser models.User

	t.Run("attempts field is initialised at signup", func(t *testing.T) {
		mockMessagingClient.EXPECT().SendInstantEmail(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)
		mockLoggingClient.EXPECT().SaveLogEvent(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, nil)

		_, err := s.SignupWithEmail(context.Background(), signupReq)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		testUser, err = testUserDBService.GetUserByAccountID(testInstanceID, signupReq.Email)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if testUser.Account.PhoneVerificationAttempts == nil {
			t.Error("phoneVerificationAttempts should be initialised at signup")
		}
	})

	t.Run("attempts of a new user are recorded", func(t *testing.T) {
		for i := 0; i < allowedPhoneVerificationAttempts; i++ {
			ok, err := testUserDBService.ReservePhoneVerificationSlot(testInstanceID, testUser.ID.Hex(), allowedPhoneVerificationAttempts, phoneVerificationRateLimitWindow)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if !ok {
				t.Errorf("reserve #%d should have succeeded", i+1)
				return
			}
		}
		user, err := testUserDBService.GetUserByID(testInstanceID, testUser.ID.Hex())
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if len(user.Account.PhoneVerificationAttempts) != allowedPhoneVerificationAttempts {
			t.Errorf("wrong number of attempts: %d instead of %d", len(user.Account.PhoneVerificationAttempts), allowedPhoneVerificationAttempts)
		}
	})

	t.Run("send after the allowed attempts is rejected", func(t *testing.T) {
		req := &api.PhoneMsg{
			Token: &api_types.TokenInfos{
				Id:         testUser.ID.Hex(),
				InstanceId: testInstanceID,
			},
			NewPhone: "+393234567890",
		}
		// The refusal is an audit event.
		mockLoggingClient.EXPECT().SaveLogEvent(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, in *loggingAPI.NewLogEvent, _ ...grpc.CallOption) (*api_types.ServiceStatus, error) {
				if in.EventName != LOG_EVENT_PHONE_ADD || in.EventType != loggingAPI.LogEventType_SECURITY ||
					in.Msg != "outcome=rate_limited_account phone=+39***7890" {
					t.Errorf("unexpected audit event: %v", in)
				}
				return nil, nil
			})
		_, err := s.AddPhoneNumber(context.Background(), req)
		if status.Code(err) != codes.ResourceExhausted {
			t.Errorf("wrong error code: %v instead of %v", status.Code(err), codes.ResourceExhausted)
			return
		}
		ok, msg := shouldHaveGrpcErrorStatus(err, "too many phone verification attempts, try again later")
		if !ok {
			t.Error(msg)
		}
	})
}

func TestAddPhoneNumberEndpoint(t *testing.T) {
	mockWhatsApp := &mockWhatsAppClient{}

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		whatsAppClient: mockWhatsApp,
		whatsApp: config.NewWhatsAppSettings(config.WhatsAppConfig{
			Enabled:                  true,
			VerificationTemplateLang: "en",
		}),
	}

	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_for_add_phone_cooldown@test.com",
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "test_for_add_phone_cooldown@test.com",
					ConfirmedAt: time.Now().Unix(),
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}

	t.Run("when sending fails", func(t *testing.T) {
		mockWhatsApp.err = errors.New("meta rejected the message")

		req := &api.PhoneMsg{
			Token:    &token,
			NewPhone: "+393234567002",
		}
		_, err := s.AddPhoneNumber(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "failed to send verification code")
		if !ok {
			t.Error(msg)
			return
		}

		user, err := testUserDBService.GetUserByID(testInstanceID, testUsers[0].ID.Hex())
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		ci, found := user.FindContactInfoByTypeAndAddr(models.ContactTypePhone, "+393234567002")
		if !found {
			t.Error("phone contact info not found")
			return
		}
		if ci.ConfirmationLinkSentAt != 0 {
			t.Errorf("cooldown timestamp should not be set after a failed send: %d", ci.ConfirmationLinkSentAt)
		}
		// The stored digest is the one of the code handed to the failed send.
		if code := sentPhoneCode(t, &s, user.ID.Hex()); len(code) != 6 {
			t.Errorf("verification code should be persisted even if the send fails: %q", code)
		}
		if len(user.Account.PhoneVerificationAttempts) != 1 {
			t.Errorf("wrong number of recorded attempts: %d instead of %d", len(user.Account.PhoneVerificationAttempts), 1)
		}
	})

	t.Run("when sending succeeds", func(t *testing.T) {
		mockWhatsApp.err = nil

		req := &api.PhoneMsg{
			Token:    &token,
			NewPhone: "+393234567002",
		}
		resp, err := s.AddPhoneNumber(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if resp == nil {
			t.Error("unexpected nil response")
			return
		}

		user, err := testUserDBService.GetUserByID(testInstanceID, testUsers[0].ID.Hex())
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		ci, found := user.FindContactInfoByTypeAndAddr(models.ContactTypePhone, "+393234567002")
		if !found {
			t.Error("phone contact info not found")
			return
		}
		if ci.ConfirmationLinkSentAt == 0 {
			t.Error("cooldown timestamp should be set after a successful send")
		}
		if len(user.Account.PhoneVerificationAttempts) != 2 {
			t.Errorf("wrong number of recorded attempts: %d instead of %d", len(user.Account.PhoneVerificationAttempts), 2)
		}
	})

	t.Run("when the recipient is not allowed", func(t *testing.T) {
		mockWhatsApp.err = httpClients.ErrRecipientNotAllowed

		req := &api.PhoneMsg{
			Token:    &token,
			NewPhone: "+393234567002",
		}
		_, err := s.AddPhoneNumber(context.Background(), req)
		if status.Code(err) != codes.FailedPrecondition {
			t.Errorf("wrong error code: %v instead of %v", status.Code(err), codes.FailedPrecondition)
			return
		}
		ok, msg := shouldHaveGrpcErrorStatus(err, "phone number not enabled to receive WhatsApp messages")
		if !ok {
			t.Error(msg)
		}
	})
}

func TestEditPhoneNumberEndpoint(t *testing.T) {
	mockWhatsApp := &mockWhatsAppClient{}

	s := userManagementServer{
		userDBservice:   testUserDBService,
		globalDBService: testGlobalDBService,
		Intervals: models.Intervals{
			TokenExpiryInterval:      time.Second * 2,
			VerificationCodeLifetime: 60,
		},
		whatsAppClient: mockWhatsApp,
		whatsApp: config.NewWhatsAppSettings(config.WhatsAppConfig{
			Enabled:                  true,
			VerificationTemplateLang: "en",
		}),
	}

	testUsers, err := addTestUsers([]models.User{
		{
			Account: models.Account{
				Type:      "email",
				AccountID: "test_for_edit_phone_cooldown@test.com",
			},
			ContactInfos: []models.ContactInfo{
				{
					ID:          primitive.NewObjectID(),
					Type:        "email",
					Email:       "test_for_edit_phone_cooldown@test.com",
					ConfirmedAt: time.Now().Unix(),
				},
				{
					ID:    primitive.NewObjectID(),
					Type:  "phone",
					Phone: "+393234567003",
				},
			},
		},
	})
	if err != nil {
		t.Errorf("failed to create testusers: %s", err.Error())
		return
	}

	token := api_types.TokenInfos{
		Id:         testUsers[0].ID.Hex(),
		InstanceId: testInstanceID,
	}

	t.Run("when sending fails", func(t *testing.T) {
		mockWhatsApp.err = errors.New("meta rejected the message")

		req := &api.PhoneMsg{
			Token:    &token,
			NewPhone: "+393234567004",
		}
		_, err := s.EditPhoneNumber(context.Background(), req)
		ok, msg := shouldHaveGrpcErrorStatus(err, "failed to send verification code")
		if !ok {
			t.Error(msg)
			return
		}

		user, err := testUserDBService.GetUserByID(testInstanceID, testUsers[0].ID.Hex())
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		ci, found := user.FindContactInfoByTypeAndAddr(models.ContactTypePhone, "+393234567004")
		if !found {
			t.Error("phone contact info not found")
			return
		}
		if ci.ConfirmationLinkSentAt != 0 {
			t.Errorf("cooldown timestamp should not be set after a failed send: %d", ci.ConfirmationLinkSentAt)
		}
		// The stored digest is the one of the code handed to the failed send.
		if code := sentPhoneCode(t, &s, user.ID.Hex()); len(code) != 6 {
			t.Errorf("verification code should be persisted even if the send fails: %q", code)
		}
		if len(user.Account.PhoneVerificationAttempts) != 1 {
			t.Errorf("wrong number of recorded attempts: %d instead of %d", len(user.Account.PhoneVerificationAttempts), 1)
		}
	})

	t.Run("when sending succeeds", func(t *testing.T) {
		mockWhatsApp.err = nil

		req := &api.PhoneMsg{
			Token:    &token,
			NewPhone: "+393234567004",
		}
		resp, err := s.EditPhoneNumber(context.Background(), req)
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		if resp == nil {
			t.Error("unexpected nil response")
			return
		}

		user, err := testUserDBService.GetUserByID(testInstanceID, testUsers[0].ID.Hex())
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
			return
		}
		ci, found := user.FindContactInfoByTypeAndAddr(models.ContactTypePhone, "+393234567004")
		if !found {
			t.Error("phone contact info not found")
			return
		}
		if ci.ConfirmationLinkSentAt == 0 {
			t.Error("cooldown timestamp should be set after a successful send")
		}
		if len(user.Account.PhoneVerificationAttempts) != 2 {
			t.Errorf("wrong number of recorded attempts: %d instead of %d", len(user.Account.PhoneVerificationAttempts), 2)
		}
	})

	t.Run("when the recipient is not allowed", func(t *testing.T) {
		mockWhatsApp.err = httpClients.ErrRecipientNotAllowed

		req := &api.PhoneMsg{
			Token:    &token,
			NewPhone: "+393234567004",
		}
		_, err := s.EditPhoneNumber(context.Background(), req)
		if status.Code(err) != codes.FailedPrecondition {
			t.Errorf("wrong error code: %v instead of %v", status.Code(err), codes.FailedPrecondition)
			return
		}
		ok, msg := shouldHaveGrpcErrorStatus(err, "phone number not enabled to receive WhatsApp messages")
		if !ok {
			t.Error(msg)
		}
	})
}
