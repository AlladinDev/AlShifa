package utils

import (
	"crypto/rand"
	"math/big"
)

func GenerateOTP() (randomNumber int, err error) {
	random, error := rand.Int(rand.Reader, big.NewInt(900000))

	if err != nil {
		return 0, error
	}

	return 100000 + int(random.Int64()), nil

}
