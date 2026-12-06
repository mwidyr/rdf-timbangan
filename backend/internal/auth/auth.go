// Package auth covers passwords, login tokens and the role model.
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// Roles, stored in users.role. Mapping to the client's names is in docs/02-roles-permissions.md.
const (
	RolePlantManager  = "plant_manager"  // Pengawas
	RolePlantHead     = "plant_head"     // SPV, Kepala Pelaksana
	RoleWeighingAdmin = "weighing_admin" // Anggota, Admin Timbangan
	RoleViewer        = "viewer"         // Pelihat
)

// AllRoles lists every valid role.
var AllRoles = []string{RolePlantManager, RolePlantHead, RoleWeighingAdmin, RoleViewer}

func ValidRole(r string) bool {
	for _, v := range AllRoles {
		if v == r {
			return true
		}
	}
	return false
}

// MinPasswordLength is enforced when a password is set or changed.
const MinPasswordLength = 8

func HashPassword(pw string) (string, error) {
	if len(pw) < MinPasswordLength {
		return "", fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(h), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// TokenTTL is long enough to cover a work shift without forcing a re-login mid-shift.
const TokenTTL = 12 * time.Hour

type Claims struct {
	UserID int64  `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

func SignToken(secret string, userID int64, role string) (string, error) {
	c := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TokenTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(secret))
}

var ErrInvalidToken = errors.New("invalid token")

func ParseToken(secret, token string) (*Claims, error) {
	c := &Claims{}
	t, err := jwt.ParseWithClaims(token, c, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return []byte(secret), nil
	})
	if err != nil || !t.Valid {
		return nil, ErrInvalidToken
	}
	return c, nil
}
