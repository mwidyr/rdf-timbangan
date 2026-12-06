package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestPasswordHashing(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Error("a password under the minimum length must be rejected")
	}
	h, err := HashPassword("long-enough-pw")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h, "long-enough-pw") {
		t.Error("hash must not contain the password")
	}
	if !CheckPassword(h, "long-enough-pw") || CheckPassword(h, "wrong-password") {
		t.Error("CheckPassword must accept the right password and reject a wrong one")
	}
}

func TestTokenRoundTrip(t *testing.T) {
	tok, err := SignToken("secret", 42, RoleViewer)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseToken("secret", tok)
	if err != nil || c.UserID != 42 || c.Role != RoleViewer {
		t.Fatalf("round trip failed: %+v, %v", c, err)
	}
	if _, err := ParseToken("other-secret", tok); err == nil {
		t.Error("a token signed with a different secret must be rejected")
	}
	if _, err := ParseToken("secret", "garbage"); err == nil {
		t.Error("garbage must be rejected")
	}
}

// A token signed with the "none" algorithm or an expired token must never be accepted (A-03).
func TestTokenRejectsExpiredAndUnsigned(t *testing.T) {
	expired := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: 1, Role: RoleViewer,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))},
	})
	s, _ := expired.SignedString([]byte("secret"))
	if _, err := ParseToken("secret", s); err == nil {
		t.Error("an expired token must be rejected")
	}

	none := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{UserID: 1, Role: RolePlantManager})
	s, _ = none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := ParseToken("secret", s); err == nil {
		t.Error("an unsigned token must be rejected")
	}
}

func TestValidRole(t *testing.T) {
	for _, r := range AllRoles {
		if !ValidRole(r) {
			t.Errorf("%s should be valid", r)
		}
	}
	if ValidRole("admin") || ValidRole("") {
		t.Error("unknown roles must be invalid")
	}
}
