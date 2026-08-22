package auth

import "golang.org/x/crypto/bcrypt"

const bcryptCost = 12

// dummyHash is a precomputed bcrypt hash. When a login is attempted against
// an email that doesn't exist, we still run a bcrypt compare against this
// so the response time is indistinguishable from a wrong-password attempt
// on a real account (defends against account enumeration via timing).
var dummyHash, _ = bcrypt.GenerateFromPassword(
	[]byte("dummy-password-for-constant-time-compare"), bcryptCost,
)

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// VerifyPassword returns true only if password matches hash. Pass an empty
// hash (user not found) to still burn bcrypt time against the dummy hash.
func VerifyPassword(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
