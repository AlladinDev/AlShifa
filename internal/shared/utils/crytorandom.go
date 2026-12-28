package utils

import (
	"crypto/rand"
	"encoding/base64"
)

func GenerateCryptoRandomString(length uint8) (string, error) {
	arr := make([]byte, length)
	if _, err := rand.Read(arr); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(arr), nil
}
