package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"chat-backend/internal/models"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailTaken         = errors.New("email already registered")
	ErrTokenReuse         = errors.New("refresh token reuse detected")
	ErrInvalidToken       = errors.New("invalid refresh token")
)

type Service struct {
	repo       *Repository
	jwt        *JWTManager
	refreshTTL time.Duration
}

func NewService(repo *Repository, jwt *JWTManager, refreshTTL time.Duration) *Service {
	return &Service{repo: repo, jwt: jwt, refreshTTL: refreshTTL}
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
}

func (s *Service) Register(ctx context.Context, email, password, displayName string) (*models.User, error) {
	if _, err := s.repo.GetUserByEmail(ctx, email); err == nil {
		return nil, ErrEmailTaken
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	return s.repo.CreateUser(ctx, email, hash, displayName)
}

func (s *Service) Login(ctx context.Context, email, password, ip, userAgent string) (*models.User, *TokenPair, error) {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Burn the same bcrypt time a real wrong-password attempt would
			// take, so response timing can't reveal whether the account exists.
			VerifyPassword("", password)
			return nil, nil, ErrInvalidCredentials
		}
		return nil, nil, err
	}

	if !VerifyPassword(user.PasswordHash, password) {
		return nil, nil, ErrInvalidCredentials
	}

	familyID := uuid.New()
	pair, err := s.issueTokenPair(ctx, user, familyID, ip, userAgent)
	if err != nil {
		return nil, nil, err
	}
	return user, pair, nil
}

// Refresh rotates a refresh token. The presented token is burned and a new
// one is issued in the same family. If the presented token was already
// revoked — meaning it was rotated away earlier and someone is replaying a
// stolen copy — the entire family is revoked, logging out every session
// descended from that login.
func (s *Service) Refresh(ctx context.Context, rawToken, ip, userAgent string) (*TokenPair, error) {
	hash := HashRefreshToken(rawToken)
	row, err := s.repo.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}

	if row.Revoked {
		_ = s.repo.RevokeFamily(ctx, row.FamilyID)
		return nil, ErrTokenReuse
	}

	if time.Now().After(row.ExpiresAt) {
		return nil, ErrInvalidToken
	}

	user, err := s.repo.GetUserByID(ctx, row.UserID)
	if err != nil {
		return nil, err
	}

	pair, err := s.issueTokenPair(ctx, user, row.FamilyID, ip, userAgent)
	if err != nil {
		return nil, err
	}

	newRow, err := s.repo.GetRefreshTokenByHash(ctx, HashRefreshToken(pair.RefreshToken))
	if err != nil {
		return nil, err
	}
	if err := s.repo.RevokeToken(ctx, row.ID, &newRow.ID); err != nil {
		return nil, err
	}

	return pair, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	hash := HashRefreshToken(rawToken)
	row, err := s.repo.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	return s.repo.RevokeFamily(ctx, row.FamilyID)
}

func (s *Service) issueTokenPair(ctx context.Context, user *models.User, familyID uuid.UUID, ip, userAgent string) (*TokenPair, error) {
	access, err := s.jwt.GenerateAccessToken(user.ID, user.Email)
	if err != nil {
		return nil, err
	}

	raw, err := GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	expiresAt := time.Now().Add(s.refreshTTL)
	if err := s.repo.InsertRefreshToken(ctx, user.ID, familyID, HashRefreshToken(raw), ip, userAgent, expiresAt); err != nil {
		return nil, err
	}

	return &TokenPair{AccessToken: access, RefreshToken: raw}, nil
}
