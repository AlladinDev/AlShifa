package interfaces

import (
	"context"
	"mime/multipart"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type IImageUploader interface {
	Upload(ctx context.Context, fileHeader *multipart.FileHeader, bucketName string, uniqueID primitive.ObjectID) (fileURL string, fileKey string, err error)
}
