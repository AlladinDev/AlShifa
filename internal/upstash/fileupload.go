package upstash

import (
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/customerrors"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type blobCredentials struct {
	AccessKeyID     string    `json:"accessKeyId"`
	SecretAccessKey string    `json:"secretAccessKey"`
	SessionToken    string    `json:"sessionToken"`
	Endpoint        string    `json:"endpoint"`
	Bucket          string    `json:"bucket"`
	ExpiryTime      time.Time `json:"expiryTime"`
}

type UpStashBLOB struct {
	mu                  sync.RWMutex
	upStashCredientials map[string]*blobCredentials
}

func (u *UpStashBLOB) returnBucketTokenByBucketName(bucketName string) (token string, err error) {
	switch bucketName {
	case constants.BucketDoctorProfiles:
		return os.Getenv("UPSTASH_BUCKET_TOKEN_DOCTORPROFILE"), nil
	case constants.BucketAdminProfiles:
		return os.Getenv("UPSTASH_BUCKET_TOKEN_ADMINPROFILE"), nil
	default:
		return "", customerrors.ErrNoENVFound
	}
}

func (u *UpStashBLOB) mintUpstashBlobCredientials(bucket string) (*blobCredentials, error) {
	u.mu.RLock()
	creds, ok := u.upStashCredientials[bucket]
	if ok && time.Now().Before(creds.ExpiryTime) {
		u.mu.RUnlock()
		return creds, nil
	}
	u.mu.RUnlock()

	u.mu.Lock()
	defer u.mu.Unlock()

	// Double-check pattern to avoid double minting under concurrent load
	if creds, ok := u.upStashCredientials[bucket]; ok && time.Now().Before(creds.ExpiryTime) {
		return creds, nil
	}

	upstashToken, err := u.returnBucketTokenByBucketName(bucket)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, "https://blob.upstash.io/v1/credentials", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+upstashToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var newCreds blobCredentials
	if err := json.NewDecoder(resp.Body).Decode(&newCreds); err != nil {
		return nil, err
	}

	// Buffer expiry time (8 mins out of 10)
	newCreds.ExpiryTime = time.Now().Add(8 * time.Minute)
	u.upStashCredientials[bucket] = &newCreds

	return &newCreds, nil
}

func NewUpStashFileModule() interfaces.IImageUploader {
	return &UpStashBLOB{
		upStashCredientials: make(map[string]*blobCredentials),
	}
}

func (u *UpStashBLOB) Upload(ctx context.Context, fileHeader *multipart.FileHeader, bucket string, uniqueID primitive.ObjectID) (string, string, error) {
	credientials, err := u.mintUpstashBlobCredientials(bucket)
	if err != nil {
		return "", "", err
	}

	file, err := fileHeader.Open()
	if err != nil {
		return "", "", err
	}
	defer file.Close()

	client := s3.New(s3.Options{
		Region:       "auto",
		BaseEndpoint: aws.String(credientials.Endpoint),
		Credentials: credentials.NewStaticCredentialsProvider(
			credientials.AccessKeyID,
			credientials.SecretAccessKey,
			credientials.SessionToken,
		),
	})

	// Unique object key to avoid accidental overwrites
	objectKey := fmt.Sprintf("%s_%s", uniqueID, fileHeader.Filename)
	contentType := fileHeader.Header.Get("Content-Type")

	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(credientials.Bucket),
		Key:         aws.String(objectKey),
		Body:        file,
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", "", err
	}

	url := fmt.Sprintf("https://%s.blob.upstash.io/%s", credientials.Bucket, objectKey)
	return url, objectKey, nil
}
