package utils

import (
	"crypto/rand"
)

func GenerateRandomString() string {
	return rand.Text()
}
