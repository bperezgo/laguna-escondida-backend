package product

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

var photoKeyPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidPhotoKey guards every key taken from outside, so a key can never be used as a path.
func ValidPhotoKey(key string) bool {
	return photoKeyPattern.MatchString(key)
}

func PhotoKeyFromBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
