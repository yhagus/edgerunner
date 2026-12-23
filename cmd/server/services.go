package main

import (
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/service"
)

// newArtifactStore opens the storage of the configured driver.
func newArtifactStore(cfg *conf.Artifacts, store *data.Store) (*biz.ArtifactStore, error) {
	blobs, err := data.OpenBlobs(cfg)
	if err != nil {
		return nil, err
	}
	return &biz.ArtifactStore{Repo: store, Blobs: blobs, Driver: cfg.Driver,
		Retention: time.Duration(cfg.RetentionDays) * 24 * time.Hour}, nil
}

// newUserServices builds the user and role services on the Standard use
// cases. Ending sessions goes through auth.
func newUserServices(store *data.Store, auth *biz.AuthUsecase, audit *biz.Auditor) (*service.UserService, *service.RoleService) {
	users := &service.UserService{Usecase: biz.UserUsecase{Repo: store, Auth: auth, Audit: audit}}
	roles := &service.RoleService{Roles: biz.RoleUsecase{Repo: store, Audit: audit}}
	return users, roles
}

// newAuthProfileServices builds the two Auth Profile services on one use case.
func newAuthProfileServices(store *data.Store, secrets *biz.SecretCipher, audit *biz.Auditor) (*service.SharedAuthProfileService, *service.PersonalAuthProfileService) {
	profiles := biz.AuthProfileUsecase{Repo: store, Secrets: secrets, Audit: audit}
	return &service.SharedAuthProfileService{Profiles: profiles}, &service.PersonalAuthProfileService{Profiles: profiles}
}
