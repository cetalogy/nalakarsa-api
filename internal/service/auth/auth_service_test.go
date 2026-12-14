package authservice

import (
	"errors"
	"testing"
	"time"

	"nalakarsa/internal/config"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/model"
	"nalakarsa/internal/utils"

	"github.com/google/uuid"
)

type mockUserRepository struct {
	users         map[string]*model.User
	refreshTokens map[string]*model.RefreshToken
}

func newMockUserRepository() *mockUserRepository {
	return &mockUserRepository{
		users:         make(map[string]*model.User),
		refreshTokens: make(map[string]*model.RefreshToken),
	}
}

func (m *mockUserRepository) Create(u *model.User) error {
	if _, exists := m.users[u.Email]; exists {
		return errors.New("user already exists")
	}
	u.ID = uuid.New()
	m.users[u.Email] = u
	return nil
}

func (m *mockUserRepository) GetByEmail(email string) (*model.User, error) {
	u, exists := m.users[email]
	if !exists {
		return nil, nil
	}
	return u, nil
}

func (m *mockUserRepository) GetByID(id uuid.UUID) (*model.User, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, nil
}

func (m *mockUserRepository) SetEmailVerification(userID uuid.UUID, codeHash string, expiresAt time.Time) error {
	for _, u := range m.users {
		if u.ID == userID {
			u.EmailVerificationCodeHash = codeHash
			u.EmailVerificationExpiresAt = &expiresAt
			return nil
		}
	}
	return errors.New("user not found")
}

func (m *mockUserRepository) MarkEmailVerified(userID uuid.UUID) error {
	for _, u := range m.users {
		if u.ID == userID {
			now := time.Now()
			u.EmailVerifiedAt = &now
			u.EmailVerificationCodeHash = ""
			u.EmailVerificationExpiresAt = nil
			return nil
		}
	}
	return errors.New("user not found")
}

func (m *mockUserRepository) SetPasswordResetToken(userID uuid.UUID, tokenHash string, expiresAt time.Time) error {
	for _, u := range m.users {
		if u.ID == userID {
			u.PasswordResetTokenHash = tokenHash
			u.PasswordResetTokenExpiresAt = &expiresAt
			return nil
		}
	}
	return errors.New("user not found")
}

func (m *mockUserRepository) ConsumePasswordResetToken(userID uuid.UUID, tokenHash string) error {
	for _, u := range m.users {
		if u.ID == userID && u.PasswordResetTokenHash == tokenHash && u.PasswordResetTokenExpiresAt != nil && u.PasswordResetTokenExpiresAt.After(time.Now()) {
			u.PasswordResetTokenHash = ""
			u.PasswordResetTokenExpiresAt = nil
			return nil
		}
	}
	return errors.New("invalid or expired password reset token")
}

func (m *mockUserRepository) GetByIDOrIdentifier(identifier string) (*model.User, error) {
	for _, u := range m.users {
		if u.Email == identifier || u.FullName == identifier {
			return u, nil
		}
	}
	return nil, nil
}

func (m *mockUserRepository) UpdateProfile(u *model.User) error {
	for _, existing := range m.users {
		if existing.ID == u.ID {
			existing.FirstName = u.FirstName
			existing.MiddleName = u.MiddleName
			existing.LastName = u.LastName
			existing.FullName = u.FullName
			existing.PrefixTitle = u.PrefixTitle
			existing.SuffixTitle = u.SuffixTitle
			existing.Affiliation = u.Affiliation
			existing.Location = u.Location
			existing.Expertise = u.Expertise
			existing.Industry = u.Industry
			existing.Bio = u.Bio
			existing.Mission = u.Mission
			existing.AvatarURL = u.AvatarURL
			return nil
		}
	}
	return errors.New("user not found")
}

func (m *mockUserRepository) UpdateAvatar(userID uuid.UUID, avatarURL string) error {
	for _, u := range m.users {
		if u.ID == userID {
			u.AvatarURL = avatarURL
			return nil
		}
	}
	return errors.New("user not found")
}

func (m *mockUserRepository) ListUsers(search, role string, page, limit int) ([]model.User, int64, error) {
	var result []model.User
	for _, u := range m.users {
		if role != "" && u.Role != role {
			continue
		}
		result = append(result, *u)
	}
	return result, int64(len(result)), nil
}

func (m *mockUserRepository) CreateRefreshToken(rt *model.RefreshToken) error {
	m.refreshTokens[rt.Token] = rt
	return nil
}

func (m *mockUserRepository) GetRefreshToken(token string) (*model.RefreshToken, error) {
	rt, exists := m.refreshTokens[token]
	if !exists {
		return nil, nil
	}
	return rt, nil
}

func (m *mockUserRepository) DeleteRefreshToken(token string) error {
	delete(m.refreshTokens, token)
	return nil
}

func (m *mockUserRepository) DeleteRefreshTokensByUserID(userID uuid.UUID) error {
	for t, rt := range m.refreshTokens {
		if rt.UserID == userID {
			delete(m.refreshTokens, t)
		}
	}
	return nil
}

func (m *mockUserRepository) CountActiveRefreshTokens(userID uuid.UUID) (int64, error) {
	var count int64
	for _, rt := range m.refreshTokens {
		if rt.UserID == userID {
			count++
		}
	}
	return count, nil
}

func (m *mockUserRepository) DeleteOldestRefreshTokensByUser(userID uuid.UUID, keepLatest int) error {
	if keepLatest < 0 {
		keepLatest = 0
	}
	var tokens []*model.RefreshToken
	for t, rt := range m.refreshTokens {
		if rt.UserID == userID {
			_ = t
			tokens = append(tokens, rt)
		}
	}

	if len(tokens) <= keepLatest {
		return nil
	}

	removeCount := len(tokens) - keepLatest
	removed := 0
	for token, rt := range m.refreshTokens {
		if rt.UserID == userID && removed < removeCount {
			delete(m.refreshTokens, token)
			removed++
		}
	}

	return nil
}

func (m *mockUserRepository) IncrementViewCount(userID uuid.UUID) error {
	for _, u := range m.users {
		if u.ID == userID {
			u.ViewCount++
			return nil
		}
	}
	return errors.New("user not found")
}

func (m *mockUserRepository) CountDiscussions(userID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockUserRepository) ToggleFollow(followerID, followingID uuid.UUID) (bool, error) {
	return true, nil
}

func (m *mockUserRepository) Follow(followerID, followingID uuid.UUID) error { return nil }

func (m *mockUserRepository) Unfollow(followerID, followingID uuid.UUID) error { return nil }

func (m *mockUserRepository) IsFollowing(followerID, followingID uuid.UUID) (bool, error) {
	return false, nil
}

func (m *mockUserRepository) GetFollowers(targetUserID uuid.UUID, page, limit int) ([]model.User, int64, error) {
	return []model.User{}, 0, nil
}

func (m *mockUserRepository) GetFollowing(targetUserID uuid.UUID, page, limit int) ([]model.User, int64, error) {
	return []model.User{}, 0, nil
}

func (m *mockUserRepository) CountFollowers(targetUserID uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockUserRepository) CountFollowing(targetUserID uuid.UUID) (int64, error) {
	return 0, nil
}

func TestRegisterAndLogin(t *testing.T) {
	mockRepo := newMockUserRepository()
	cfg := &config.Config{
		JWTSecret:            "test_secret",
		JWTRefreshSecret:     "test_refresh_secret",
		JWTAccessExpiration:  60,
		JWTRefreshExpiration: 3600,
	}

	authServ := NewAuthService(mockRepo, cfg)
	regReq := dto.RegisterRequest{
		Email:            "test@nalakarsa.id",
		Password:         uuid.NewString() + "Aa1!",
		Role:             "profesional",
		FirstName:        "Test",
		LastName:         "User",
		FullName:         "Test User",
		Affiliation:      "Nalakarsa Lab",
		Location:         "Indonesia",
		Expertise:        "Software",
		SecurityQuestion: "favorite_animal",
		SecurityAnswer:   "kucing",
	}

	regRes, err := authServ.Register(regReq, nil)
	if err != nil {
		t.Fatalf("Expected registration to succeed, got error: %v", err)
	}

	if regRes.User.Email != regReq.Email {
		t.Errorf("Expected registered email %s, got %s", regReq.Email, regRes.User.Email)
	}
	_, err = authServ.Register(regReq, nil)
	if err == nil {
		t.Errorf("Expected duplicate registration to fail, but it succeeded")
	}
	loginReq := dto.LoginRequest{
		Email:    "test@nalakarsa.id",
		Password: regReq.Password,
	}

	loginData, err := authServ.Login(loginReq, nil)
	if err != nil {
		t.Fatalf("Expected login to succeed, got error: %v", err)
	}

	if loginData.AccessToken == "" {
		t.Errorf("Expected access token to be generated, got empty string")
	}

	if loginData.RefreshToken == "" {
		t.Errorf("Expected refresh token to be generated, got empty string")
	}

	if loginData.User.Email != loginReq.Email {
		t.Errorf("Expected logged-in user email %s, got %s", loginReq.Email, loginData.User.Email)
	}
	invalidLoginReq := dto.LoginRequest{
		Email:    "test@nalakarsa.id",
		Password: loginReq.Password + "x",
	}

	_, err = authServ.Login(invalidLoginReq, nil)
	if err == nil {
		t.Errorf("Expected login with wrong password to fail, but it succeeded")
	}
}

func TestRegisterValidatesRoleSpecificField(t *testing.T) {
	tests := []struct {
		name      string
		role      string
		industry  string
		expertise string
		wantErr   bool
	}{
		{name: "praktisi requires industry", role: "praktisi", expertise: "", wantErr: true},
		{name: "praktisi accepts industry", role: "praktisi", industry: "Manufaktur", expertise: "", wantErr: false},
		{name: "akademisi requires expertise", role: "akademisi", industry: "", expertise: "", wantErr: true},
		{name: "profesional requires expertise", role: "profesional", industry: "", expertise: "Software", wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := newMockUserRepository()
			cfg := &config.Config{JWTSecret: "test_secret", JWTRefreshSecret: "test_refresh_secret", JWTAccessExpiration: 60, JWTRefreshExpiration: 3600}
			authServ := NewAuthService(mockRepo, cfg)
			_, err := authServ.Register(dto.RegisterRequest{
				Email: "role-" + tt.role + "-" + tt.name + "@nalakarsa.id", Password: uuid.NewString() + "Aa1!", Role: tt.role,
				FirstName: "Test", LastName: "User", FullName: "Test User", Affiliation: "Nalakarsa", Location: "Indonesia",
				Expertise: tt.expertise, Industry: tt.industry, SecurityQuestion: "favorite_animal", SecurityAnswer: "kucing",
			}, nil)
			if tt.wantErr && err == nil {
				t.Fatal("expected role-specific validation error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected registration to succeed, got %v", err)
			}
		})
	}
}

func TestPasswordResetTokenCanOnlyBeUsedOnce(t *testing.T) {
	mockRepo := newMockUserRepository()
	answerHash, err := utils.HashPassword(normalizeSecurityAnswer("kucing"))
	if err != nil {
		t.Fatal(err)
	}
	user := &model.User{Email: "reset@nalakarsa.id", PasswordHash: "old", SecurityQuestion: "favorite_animal", SecurityAnswerHash: answerHash, Role: "profesional", Status: "active", FirstName: "Reset", LastName: "User", FullName: "Reset User", Affiliation: "Nalakarsa", Location: "Indonesia", Expertise: "Software"}
	if err := mockRepo.Create(user); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWTSecret: "test_secret", JWTRefreshSecret: "test_refresh_secret", JWTAccessExpiration: 60, JWTRefreshExpiration: 3600}
	authServ := NewAuthService(mockRepo, cfg)
	authServ.(*authService).email = nil
	tokenValue, err := authServ.RequestPasswordReset(dto.ForgotPasswordRequest{Email: user.Email, SecurityQuestion: "favorite_animal", SecurityAnswer: "kucing"})
	if err != nil {
		t.Fatalf("request reset: %v", err)
	}
	if err := authServ.ResetPassword(dto.ResetPasswordRequest{Token: tokenValue, NewPassword: uuid.NewString() + "Aa1!"}); err != nil {
		t.Fatalf("first reset: %v", err)
	}
	if err := authServ.ResetPassword(dto.ResetPasswordRequest{Token: tokenValue, NewPassword: uuid.NewString() + "Aa1!"}); err == nil {
		t.Fatal("expected reset token reuse to fail")
	}
}
