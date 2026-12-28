package dtos

import "time"

type JwtAuthToken struct {
	ID           string    `json:"id"`
	ExpiresAt    time.Time `json:"expiresAt"`
	UserRole     string    `json:"userRole"`
	IssuedAt     time.Time `json:"issuedAt"`
	MobileNumber uint64    `json:"mobileNumber"`
}
