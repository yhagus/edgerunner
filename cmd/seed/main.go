package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
)

func main() {
	firstAdmin := flag.Bool("first-admin", false, "create the administrator only while no account has the admin role")
	flag.Parse()
	if err := run(*firstAdmin); err != nil {
		log.Fatal(err)
	}
}

func run(firstAdmin bool) error {
	cfg, err := conf.Load()
	if err != nil {
		return err
	}
	// With an administrator in place -first-admin needs no seed credentials.
	if !firstAdmin {
		if err := cfg.ValidateSeed(); err != nil {
			return err
		}
	}
	pool, err := data.Open(cfg)
	if err != nil {
		return errors.New("check database configuration")
	}
	defer pool.Close()
	store, err := data.NewStore(pool)
	if err != nil {
		return errors.New("cannot open database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if firstAdmin {
		exists, err := store.HasAdministrator(ctx)
		if err != nil {
			return errors.New("seed failed: check migrations and database connectivity")
		}
		if exists {
			if err := biz.SeedRoles(ctx, store); err != nil {
				return errors.New("seed failed: cannot update the system roles")
			}
			return nil
		}
		if err := cfg.ValidateSeed(); err != nil {
			return err
		}
	}
	if err := biz.Seed(ctx, store, cfg.SeedAdminEmail, cfg.SeedAdminPassword); err != nil {
		return errors.New("seed failed: check migrations, database connectivity and administrator credentials")
	}
	return nil
}
