package service

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	authConfig "github.com/smartcontractkit/chainlink-canton/authentication/config"
	"github.com/smartcontractkit/chainlink-canton/eds/config"
)

// A store failing at startup (here: the participant endpoint refuses the connection) must
// surface as RunEDS returning the error promptly, not leave RunEDS hanging on the startup
// select waiting for a backfill that can never complete.
func TestRunEDSSurfacingStartupStoreError(t *testing.T) {
	t.Parallel()

	// Port 1 on loopback is never served: the store's first ledger call fails fast.
	cfg := &config.Config{
		ChainSelector: "8706591216959472610", // CANTON_LOCALNET
		Server: config.ServerConfig{
			Host:                "127.0.0.1",
			Port:                59999,
			MaxRequestSizeBytes: 10 << 20,
		},
		Node: config.NodeConfig{
			URL: "localhost:1",
			AuthConfig: authConfig.AuthConfig{
				Type:   authConfig.AuthTypeInsecureStatic,
				UserID: "local-user",
				// Structurally valid JWT (three base64 segments), required by the jwt
				// validation tag; never sent anywhere, the connection is refused first.
				JWT: "eyJhbGciOiJIUzI1NiJ9.eyJhdWQiOiJ0ZXN0In0.c2ln",
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	err := RunEDS(ctx, zerolog.Nop(), cfg)
	require.Error(t, err)
	require.ErrorContains(t, err, "failed to run active contract store")
	require.NotErrorIs(t, err, context.DeadlineExceeded, "RunEDS must not hang when a store fails at startup")
}
