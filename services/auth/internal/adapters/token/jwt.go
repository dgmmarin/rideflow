// Package token provides a JWT-based implementation of ports.TokenIssuer.
package token

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"rideflow.io/auth/internal/domain"
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
)

type JWTIssuer struct {
	key []byte
}

func New(signingKey string) *JWTIssuer {
	return &JWTIssuer{key: []byte(signingKey)}
}

func (j *JWTIssuer) Issue(userID, role string) (*domain.TokenPair, error) {
	now := time.Now().UTC()
	claims := jwt.MapClaims{
		"sub":  userID,
		"role": role,
		"iat":  now.Unix(),
		"exp":  now.Add(accessTTL).Unix(),
		"jti":  uuid.New().String(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	access, err := tok.SignedString(j.key)
	if err != nil {
		return nil, fmt.Errorf("sign access token: %w", err)
	}
	// Refresh token is a random UUID — no claims needed; the DB record holds the user link.
	refresh := uuid.New().String()
	return &domain.TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(accessTTL.Seconds()),
	}, nil
}

func (j *JWTIssuer) ParseClaims(accessToken string) (userID, role string, err error) {
	tok, err := jwt.Parse(accessToken, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return j.key, nil
	})
	if err != nil {
		return "", "", fmt.Errorf("parse token: %w", err)
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok || !tok.Valid {
		return "", "", errors.New("invalid token claims")
	}
	sub, _ := claims["sub"].(string)
	rl, _ := claims["role"].(string)
	return sub, rl, nil
}
