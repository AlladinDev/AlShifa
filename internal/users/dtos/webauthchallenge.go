package dtos

type RP struct {
	ID   string `json:"id,omitempty" bson:"id,omitempty"`
	Name string `json:"name" bson:"name"`
}

type User struct {
	ID          string `json:"id" bson:"id"` // Base64URL-encoded bytes (e.g., from your ObjectID)
	Name        string `json:"name" bson:"name"`
	DisplayName string `json:"displayName" bson:"displayName"`
}

type PublicKeyCredParam struct {
	Type string `json:"type"`
	Alg  int    `json:"alg"`
}

type CredentialDescriptor struct {
	Type string `json:"type"`
	ID   string `json:"id"` // Base64URL-encoded credential ID returned by authenticator
}

// 1. Send this for Registration (navigator.credentials.create)
type WebAuthnRegisterOptions struct {
	Challenge        string               `json:"challenge"`
	RP               RP                   `json:"rp"`
	User             User                 `json:"user"`
	PubKeyCredParams []PublicKeyCredParam `json:"pubKeyCredParams"`
}

// 2. Send this for Login (navigator.credentials.get)
type WebAuthnLoginOptions struct {
	Challenge        string                 `json:"challenge"`
	RPID             string                 `json:"rpId,omitempty"`
	AllowCredentials []CredentialDescriptor `json:"allowCredentials,omitempty"`
}
