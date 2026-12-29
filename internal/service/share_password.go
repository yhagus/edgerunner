package service

import (
	"github.com/alexedwards/argon2id"

	"edgerunner/internal/biz"
)

func sharePasswordDigest(password string) (string, error) {
	if password == "" {
		return "", nil
	}
	if len(password) > 128 {
		return "", biz.Forbidden
	}
	return argon2id.CreateHash(password, argon2id.DefaultParams)
}
