package auth

import "crypto/subtle"

func constantTimeCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// ConstantTimeComparePublic compares two strings in constant time.
func ConstantTimeComparePublic(a, b string) bool {
	return constantTimeCompare(a, b)
}
