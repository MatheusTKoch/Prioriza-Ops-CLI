package tui

import "golang.org/x/crypto/bcrypt"

// ValidateTabPassword reports whether password matches the bcrypt hash from config.
func ValidateTabPassword(password, hash string) bool {
	if password == "" || hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
