package service

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/linhnq2000/upload-backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	repo   domain.IUserRepository
	secret []byte
}

func NewAuthService(repo domain.IUserRepository) *AuthService {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "super-secret-key"
	}
	return &AuthService{
		repo:   repo,
		secret: []byte(secret),
	}
}

func (s *AuthService) Register(ctx context.Context, username, email, password, role string, permissions []string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	user := &domain.User{
		Username:    username,
		Email:       email,
		Password:    string(hashedPassword),
		Role:        role,
		Permissions: permissions,
	}

	return s.repo.Create(ctx, user)
}

func (s *AuthService) Login(ctx context.Context, username, password string) (*domain.AuthResponse, error) {
	user, err := s.repo.GetByUsername(ctx, username)
	if err != nil {
		return nil, errors.New("invalid credentials")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, errors.New("invalid credentials")
	}

	return s.generateTokens(user)
}

func (s *AuthService) generateTokens(user *domain.User) (*domain.AuthResponse, error) {
	// Access Token (1 Hour)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":         user.ID,
		"user":        user.Username,
		"role":        user.Role,
		"permissions": user.Permissions,
		"exp":         time.Now().Add(time.Hour * 2).Unix(),
	})
	t, err := token.SignedString(s.secret)
	if err != nil {
		return nil, err
	}

	// Refresh Token (7 Days)
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  user.ID,
		"user": user.Username, // Add username to easily fetch user later
		"type": "refresh",
		"exp":  time.Now().Add(time.Hour * 24 * 7).Unix(),
	})
	rt, err := refreshToken.SignedString(s.secret)
	if err != nil {
		return nil, err
	}

	return &domain.AuthResponse{
		Token:        t,
		RefreshToken: rt,
		User:         user,
	}, nil
}

func (s *AuthService) RefreshToken(ctx context.Context, rtString string) (*domain.AuthResponse, error) {
	// Verify refresh token
	token, err := jwt.Parse(rtString, func(token *jwt.Token) (interface{}, error) {
		return s.secret, nil
	})

	if err != nil || !token.Valid {
		return nil, errors.New("invalid refresh token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["type"] != "refresh" {
		return nil, errors.New("invalid token type")
	}

	username, ok := claims["user"].(string)
	if !ok {
		return nil, errors.New("invalid token claims")
	}

	// Fetch user from DB
	user, err := s.repo.GetByUsername(ctx, username)
	if err != nil {
		return nil, errors.New("user not found")
	}

	// Generate new tokens
	return s.generateTokens(user)
}

func (s *AuthService) VerifyToken(tokenString string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return s.secret, nil
	})

	if err != nil || !token.Valid {
		return nil, errors.New("unauthorized")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}

	return claims, nil
}
