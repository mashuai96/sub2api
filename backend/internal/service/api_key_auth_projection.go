package service

import "context"

// This proof belongs only to one primary read. It is not a cached authority
// flag and must not be copied into APIKeyAuthSnapshot.
type APIKeyAuthProjection struct {
	Key             *APIKey
	GroupPolicyRead bool
}

type APIKeyAuthProjectionReader interface {
	GetByKeyForAuthProjection(context.Context, string) (*APIKeyAuthProjection, error)
}
