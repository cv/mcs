package cli

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/cv/mcs/internal/api"
	"github.com/cv/mcs/internal/cache"
	"github.com/cv/mcs/internal/config"
)

// createAPIClient creates an API client with cached credentials if available.
func isRefreshOnly(cliCfg *CLIConfig) bool {
	return os.Getenv("MCS_REFRESH_ONLY") == "1" || (cliCfg != nil && cliCfg.RefreshOnly)
}

func createAPIClient(ctx context.Context) (*api.Client, error) {
	// Get CLI config from context.
	cliCfg := ConfigFromContext(ctx)
	configFile := ""
	cacheFile := ""
	if cliCfg != nil {
		configFile = cliCfg.ConfigFile
		cacheFile = cliCfg.CacheFile
	}

	// Load configuration.
	cfg, err := config.Load(configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	refreshOnly := isRefreshOnly(cliCfg)
	validate := cfg.Validate
	if refreshOnly {
		validate = cfg.ValidateRefreshOnly
	}
	if err := validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	// Create API client.
	client, err := api.NewClient(cfg.Email, cfg.Password, cfg.Region)
	if err != nil {
		return nil, fmt.Errorf("failed to create API client: %w", err)
	}
	client.SetCountry(cfg.Country)
	client.SetRefreshOnly(refreshOnly)
	if os.Getenv("MCS_DEBUG") != "" {
		client.SetDebug(true)
	}

	// Try to load cached credentials (ignore errors - client will authenticate normally).
	var cachedCreds *cache.TokenCache
	if cacheFile != "" {
		cachedCreds, _ = cache.LoadFrom(cacheFile)
	} else {
		cachedCreds, _ = cache.Load()
	}

	// If we have valid cached credentials, use them.
	if cachedCreds != nil {
		client.RestoreSession(cachedCreds)
	}

	return client, nil
}

// saveClientCache saves the client's current credentials to cache.
func saveClientCache(ctx context.Context, client *api.Client) {
	accessToken, expirationTs, encKey, signKey := client.GetCredentials()

	// Only save if we have valid credentials.
	if accessToken == "" || expirationTs == 0 || encKey == "" || signKey == "" {
		return
	}

	tokenCache := client.CachedSession()

	// Get cache file from context.
	cliCfg := ConfigFromContext(ctx)
	cacheFile := ""
	if cliCfg != nil {
		cacheFile = cliCfg.CacheFile
	}

	var err error
	if cacheFile != "" {
		err = cache.SaveTo(tokenCache, cacheFile)
	} else {
		err = cache.Save(tokenCache)
	}

	if err != nil {
		// Log the error but don't fail the command.
		// Cache save failures shouldn't break the CLI.
		log.Printf("Warning: failed to save token cache: %v", err)
	}
}

// VehicleInfo contains identification information about a vehicle.
type VehicleInfo struct {
	InternalVIN api.InternalVIN
	VIN         string
	Nickname    string
	ModelName   string
	ModelYear   string
}

// setupVehicleClient is a shared helper that creates the API client and retrieves vehicle info.
// It returns the authenticated client and full vehicle info, deferring cache save to the caller.
func setupVehicleClient(ctx context.Context) (*api.Client, VehicleInfo, error) {
	client, err := createAPIClient(ctx)
	if err != nil {
		return nil, VehicleInfo{}, err
	}

	defer saveClientCache(ctx, client) // preserve rotated tokens even if a later request fails
	vecBaseInfos, err := client.GetVecBaseInfos(ctx)
	if err != nil {
		return nil, VehicleInfo{}, fmt.Errorf("failed to get vehicle info: %w", err)
	}

	internalVINStr, err := vecBaseInfos.GetInternalVIN()
	if err != nil {
		return nil, VehicleInfo{}, err
	}

	vin, nickname, modelName, modelYear, _ := vecBaseInfos.GetVehicleInfo()

	vehicleInfo := VehicleInfo{
		InternalVIN: api.InternalVIN(internalVINStr),
		VIN:         vin,
		Nickname:    nickname,
		ModelName:   modelName,
		ModelYear:   modelYear,
	}

	return client, vehicleInfo, nil
}

// withVehicleClient handles the common CLI setup: create client, get VIN, execute command, save cache.
// The callback receives the context, authenticated client, and the vehicle's internal VIN.
func withVehicleClient(ctx context.Context, fn func(context.Context, *api.Client, api.InternalVIN) error) error {
	client, vehicleInfo, err := setupVehicleClient(ctx)
	if err != nil {
		return err
	}
	defer saveClientCache(ctx, client)

	return fn(ctx, client, vehicleInfo.InternalVIN)
}

// withVehicleClientEx handles CLI setup and provides extended vehicle info.
// The callback receives the context, authenticated client, and full vehicle info.
func withVehicleClientEx(ctx context.Context, fn func(context.Context, *api.Client, VehicleInfo) error) error {
	client, vehicleInfo, err := setupVehicleClient(ctx)
	if err != nil {
		return err
	}
	defer saveClientCache(ctx, client)

	return fn(ctx, client, vehicleInfo)
}
