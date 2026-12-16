package main

import (
	"bar/api"
	"bar/autogen"
	"bar/internal/config"
	"bar/internal/db"
	"bar/internal/db/postgres"
	"bar/internal/models"
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

func main() {
	c := config.GetConfig()

	opts := db.NewDatabaseOptions(c.PostgresConfig.DSN, c.PostgresConfig.Timeout)
	database := postgres.NewPostgresBackend(opts)

	if err := database.Connect(); err != nil {
		logrus.Panic(err)
	}
	defer database.Disconnect()

	// Create default superadmin only if card_id "1" does not already exist
	if _, err := database.GetAccountByCard(context.Background(), "1"); errors.Is(err, db.ErrNotFound) {
		acc := &models.Account{
			Account: autogen.Account{
				CardId:    autogen.OptionalString("1"),
				Id:        uuid.New(),
				Role:      autogen.AccountSuperAdmin,
				State:     autogen.AccountOK,
				PriceRole: autogen.AccountPriceCeten,
			},
		}
		acc.SetPin("1234")
		if err := database.CreateAccount(context.Background(), acc); err == nil {
			logrus.Infof("Created default user : %#+v", acc)
		}
	}

	s := api.NewServer(database)

	if err := s.Serve(&c); err != nil {
		logrus.Panic(err)
	}
}
