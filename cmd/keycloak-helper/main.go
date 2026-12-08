package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/thomasbuchinger/homelab-api/pkg/api"
	"github.com/thomasbuchinger/homelab-api/pkg/common"
	keycloakhelper "github.com/thomasbuchinger/homelab-api/pkg/keycloak-helper"
)

func main() {
	common.SetupViperConfig()
	serverConfig := common.GetServerConfig()
	logger := serverConfig.RootLogger.Named("KeycloakHelper")
	router := api.SetupDefaultRouter()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("keycloak-helper failed: %v", r)
			logger.Sync()
			os.Exit(1)
		}
	}()
	defer stop()

	go func() {
		logger.Infof("Starting keycloak-helper on %s", serverConfig.BindAddr)
		if err := router.Run(serverConfig.BindAddr); err != nil {
			panic(fmt.Errorf("router: %w", err))
		}
	}()

	// Start SyncLoop
	keycloakhelper.SyncLoop(ctx, logger)
	logger.Info("keycloak-helper shut down") // We are only getting here if we exit without a panic
}
