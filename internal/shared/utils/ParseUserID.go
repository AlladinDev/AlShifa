package utils

import (
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func ParseUserID(userID any) (primitive.ObjectID, error) {
	if userID == "" || userID == nil {
		return primitive.NilObjectID, errors.New("userID missing")
	}

	userIDStr, ok := userID.(string)
	if !ok {
		return primitive.NilObjectID, errors.New("invalid UserID failed to parse it into string")
	}

	fmt.Println(userIDStr)
	userMongoDBID, mongoErr := primitive.ObjectIDFromHex(userIDStr)
	if mongoErr != nil {
		return primitive.NilObjectID, mongoErr
	}

	return userMongoDBID, nil
}
