package rest

import "umix/internal/service/auth"

type tokenValidator interface {
	ValidateAccessToken(token string) (*auth.TokenParsed, error)
}
