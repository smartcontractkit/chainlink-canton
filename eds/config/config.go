package config

import (
	"fmt"
	"io"
	"maps"
	"reflect"
	"time"

	"dario.cat/mergo"
	"github.com/BurntSushi/toml"
	"github.com/go-playground/validator/v10"

	authConfig "github.com/smartcontractkit/chainlink-canton/authentication/config"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2"
)

// DefaultReceiverCheckResultCacheTTL is the default memoization duration for
// receiver check results when ReceiverCheckConfig.ResultCacheTTL is unset.
const DefaultReceiverCheckResultCacheTTL = 5 * time.Minute

func DefaultConfig() *Config {
	return &Config{
		ChainSelector: "",
		Server: ServerConfig{
			MaxRequestSizeBytes: 1024 * 1024 * 10, // 10MiB
		},
		Node:       NodeConfig{MaxGRPCRecvMsgSizeBytes: DefaultMaxGRPCRecvMsgSizeBytes},
		Monitoring: MonitoringConfig{},
		GlobalAPIConfig: GlobalAPIConfig{
			MaxBatchSize: 1024,
		},
		CCIPAPIConfig:      CCIPAPIConfig{},
		CCVAPIConfig:       CCVAPIConfig{},
		ExecutorAPIConfig:  ExecutorAPIConfig{},
		TokenPoolAPIConfig: TokenPoolAPIConfig{},
		TokenStandardAPIConfig: TokenStandardAPIConfig{
			SupplyCacheTTL: time.Second * 10,
		},
		RegistryAPIConfig: RegistryAPIConfig{},
	}
}

type Config struct {
	ChainSelector string           `toml:"chain_selector" validate:"required"`
	Server        ServerConfig     `toml:"server" validate:"required"`
	Node          NodeConfig       `toml:"node" validate:"required"`
	Monitoring    MonitoringConfig `toml:"monitoring"`

	// API Configs
	GlobalAPIConfig        GlobalAPIConfig        `toml:"global_api"`
	CCIPAPIConfig          CCIPAPIConfig          `toml:"ccip_api"`
	CCVAPIConfig           CCVAPIConfig           `toml:"ccv_api"`
	ExecutorAPIConfig      ExecutorAPIConfig      `toml:"executor_api"`
	TokenPoolAPIConfig     TokenPoolAPIConfig     `toml:"token_pool_api"`
	TokenStandardAPIConfig TokenStandardAPIConfig `toml:"token_standard_api"`
	RegistryAPIConfig      RegistryAPIConfig      `toml:"registry_api"`
}

type ServerConfig struct {
	Host                string `toml:"host" validate:"required"`
	Port                uint16 `toml:"port" validate:"required,port"`
	MaxRequestSizeBytes int64  `toml:"max_request_size_bytes" validate:"required"`
}

// DefaultMaxGRPCRecvMsgSizeBytes is the default maximum size of a single gRPC message the
// Ledger API client accepts from the participant. The participant delivers one transaction
// (or one active-contract entry) per message and repeats a contract's payload for every
// representation requested (verbose create arguments, created-event blob, interface view),
// so a transaction of size S can arrive as a message of up to ~3S. Canton's default
// synchronizer maxRequestSize is 10MiB, hence 3 x 10MiB plus headroom.
const DefaultMaxGRPCRecvMsgSizeBytes = 64 << 20 // 64MiB

type NodeConfig struct {
	URL        string                `toml:"url" validate:"required,url"`
	AuthConfig authConfig.AuthConfig `toml:"auth" validate:"required"`
	MaxRetries int                   `toml:"max_retries"`
	// MaxGRPCRecvMsgSizeBytes is the maximum size in bytes of a single gRPC message the
	// Ledger API client accepts from the participant. The participant delivers one
	// transaction (or one active-contract entry) per message and repeats a contract's
	// payload for every representation requested (verbose create arguments,
	// created-event blob, interface view), so a transaction of size S can arrive as a
	// message of up to ~2S. Canton's default synchronizer maxRequestSize is 10MiB, hence
	// the 64MiB default. There is no smaller representation of a ledger element, so an
	// update that exceeds even this limit cannot be skipped: the store fails closed with
	// an actionable error instead.
	MaxGRPCRecvMsgSizeBytes int `toml:"max_grpc_recv_msg_size_bytes" validate:"required,min=4194304"`
}

// Global API

type GlobalAPIConfig struct {
	// The maximum number of disclosures that can be requested in a single batch request.
	MaxBatchSize int `toml:"max_batch_size" validate:"required"`
}

// CCIP API

type CCIPAPIConfig struct {
	Enabled bool `toml:"enabled"`

	// CcipOwner is the party that owns all the CCIP contracts (OnRamp, OffRamp, ...) and
	// receives the fees paid in the fee token.
	CcipOwner string `toml:"ccip_owner" validate:"required_if=Enabled true,omitempty"`

	PerPartyRouterFactory ContractIdentifier `toml:"per_party_router_factory" validate:"required_if=Enabled true,omitempty"`
	OnRamp                ContractIdentifier `toml:"on_ramp" validate:"required_if=Enabled true,omitempty"`
	OffRamp               ContractIdentifier `toml:"off_ramp" validate:"required_if=Enabled true,omitempty"`
	GlobalConfig          ContractIdentifier `toml:"global_config" validate:"required_if=Enabled true,omitempty"`
	TokenAdminRegistry    ContractIdentifier `toml:"token_admin_registry" validate:"required_if=Enabled true,omitempty"`
	RMNRemote             ContractIdentifier `toml:"rmn_remote" validate:"required_if=Enabled true,omitempty"`
	FeeQuoter             ContractIdentifier `toml:"fee_quoter" validate:"required_if=Enabled true,omitempty"`
	// GlobalTokenSenderReceiver is the single Chainlink-operated orchestrator
	// contract used for all DA Registry token transfers in both directions. Its
	// disclosure is static (created once, never consumed) and served via the
	// dedicated lookup endpoint.
	// Optional: if not set, the CCIP API will not serve the API endpoint.
	GlobalTokenSenderReceiver ContractIdentifier `toml:"global_token_sender_receiver,omitempty" validate:"omitempty"`

	// ReceiverCheck optionally enables the receiver vetting check endpoint. When
	// unset, the endpoint is not served (clients treat this as "not implemented").
	ReceiverCheck *ReceiverCheckConfig `toml:"receiver_check" validate:"omitnil"`

	// FeeTokens configures the supported fee tokens, keyed by an alias that uniquely identifies
	// the fee token within this config. A fee token itself is uniquely identified by the
	// combination of its token id and admin party.
	// If a fee token has a factory configured, the CCIP API returns the transfer factory
	// disclosures for the fee token, otherwise clients have to get these from the
	// TransferFactory API themselves.
	FeeTokens map[string]FeeToken `toml:"fee_tokens" validate:"dive"`
}

// ReceiverCheckConfig configures the CCIP API's receiver vetting check, a best-effort
// check that a message receiver's hosting participants have vetted the packages
// required to interact with CCIP, so that senders on other chains can be warned
// before sending (and potentially sticking) a message/token transfer to them.
type ReceiverCheckConfig struct {
	// RequiredPackageNames are the package names that a receiver's hosting
	// participants must have vetted (any version) to be considered able to
	// interact with CCIP.
	RequiredPackageNames []string `toml:"required_package_names" validate:"required,min=1"`

	// SynchronizerID optionally restricts the vetting check to a single synchronizer.
	// If unset, the vetting states of all synchronizers the EDS node is connected to
	// are considered.
	SynchronizerID string `toml:"synchronizer_id" validate:"omitempty"`

	// ResultCacheTTL is how long a receiver check result is memoized before the
	// check is performed again. Negative values are invalid. Zero defaults to
	// DefaultReceiverCheckResultCacheTTL.
	// In TOML it can be specified either as a Go duration string (e.g. "5m",
	// "30s", "1h" - see time.ParseDuration) or as a raw integer nanosecond count
	// (e.g. 300000000000 for 5m).
	ResultCacheTTL time.Duration `toml:"result_cache_ttl" validate:"gte=0"`
}

// FeeToken configures a token that can be used to pay CCIP message fees.
type FeeToken struct {
	// TokenId is the token id of the fee token's instrument.
	TokenId string `toml:"token_id" validate:"required"`
	// Admin is the admin party of the fee token's instrument.
	Admin string `toml:"admin" validate:"required"`

	// Factory is the transfer factory configuration for the fee token, optional.
	Factory *Factory `toml:"factory" validate:"omitnil"`
}

// CCV API

type CCV struct {
	ContractIdentifier
}

type CCVAPIConfig struct {
	Enabled bool  `toml:"enabled"`
	CCVs    []CCV `toml:"ccvs" validate:"required_if=Enabled true,dive"`
}

// Executor API

type Executor struct {
	ContractIdentifier
}

type ExecutorAPIConfig struct {
	Enabled   bool       `toml:"enabled"`
	Executors []Executor `toml:"executors" validate:"required_if=Enabled true,dive"`
}

// Token Pool API

type TokenPoolType string

const (
	TokenPoolTypeLockRelease TokenPoolType = "lockRelease"
	TokenPoolTypeBurnMint    TokenPoolType = "burnMint"
)

type FactoryType string

const (
	FactoryTypeDisabled    FactoryType = ""
	FactoryTypeAddress     FactoryType = "address"
	FactoryTypeURL         FactoryType = "url"
	FactoryTypeURLRequests FactoryType = "urlRequests"
)

type Factory struct {
	Type FactoryType `toml:"type" validate:"oneof='' address url urlRequests"`

	TemplateId      *string                    `toml:"template_id" validate:"required_if=Type address"`
	Party           *string                    `toml:"party" validate:"required_if=Type address"`
	InstanceAddress *contracts.InstanceAddress `toml:"instance_address" validate:"required_if=Type address"`

	TokenStandardURL        *string                `toml:"token_standard_url" validate:"excluded_unless=Type url|excluded_unless=Type urlRequests,required_if=Type url,required_if=Type urlRequests,omitnil,url"`
	TokenStandardAuthConfig *authConfig.AuthConfig `toml:"token_standard_auth" validate:"excluded_unless=Type url|excluded_unless=Type urlRequests"`

	// BridgeHoldingsURL opts into fetching pool holdings via DA's bridge API
	// (e.g. "https://<host>/api/bridge/v0/ccip/holdings") when the store can't
	// see the owner's holdings. Unset: no bridge fetching.
	BridgeHoldingsURL *string `toml:"bridge_holdings_url" validate:"excluded_unless=Type url|excluded_unless=Type urlRequests,omitempty,url"`
}

type TokenPool struct {
	ContractIdentifier
	Type TokenPoolType `toml:"type" validate:"required,oneof=lockRelease burnMint"`

	// The owner party of the token pool.
	PoolOwner string `toml:"pool_owner" validate:"required"`

	// MaxHoldings caps how many holdings the token pool API returns per send/execute response
	// (and thus how many input holdings a release may consume). Zero means unlimited.
	MaxHoldings int `toml:"max_holdings" validate:"gte=0"`

	Factory             *Factory             `toml:"factory" validate:"omitnil"`
	TransferPreapproval *TransferPreapproval `toml:"transfer_preapproval" validate:"omitnil"`
}

type TransferPreapproval struct {
	ContextKey string `toml:"context_key" validate:"required"`
	TemplateId string `toml:"template_id" validate:"required"`
}

type TokenPoolAPIConfig struct {
	Enabled bool `toml:"enabled"`
	// TokenPools is keyed by instance_address (contracts.InstanceAddress.Hex()) so layered configs merge per pool.
	// Not required_if=Enabled true: an instance running purely on registry-discovered pools may start with none.
	TokenPools map[string]TokenPool `toml:"token_pools" validate:"dive"`
}

// RegistryAPIConfig configures EDS's registry observer party, used to detect Registry-deployed
// token pools that name it as an observer. PartyID is EDS's own party - it is never a pool's
// owner party, which is a separate, per-pool party EDS has no rights over.
type RegistryAPIConfig struct {
	Enabled bool   `toml:"enabled"`
	PartyID string `toml:"party_id" validate:"required_if=Enabled true"`
	// TokenStandardURL is the base URL of the token-standard (DA registry) backend used to
	// resolve burn-mint/transfer factories for discovered pools (URL factory mode — resolved
	// over HTTP at serve time, so EDS needs no ledger visibility into the factory contract).
	// Required when enabled: without it, discovered pools get no factory and send/execute
	// aborts on-ledger (the pool requires the factory CID in the choice context).
	TokenStandardURL string `toml:"token_standard_url" validate:"required_if=Enabled true,omitempty,url"`
	// BridgeHoldingsURL opts discovered pools into fetching pool holdings via
	// DA's bridge API when the store can't see the owner's holdings. Unset: no
	// bridge fetching.
	BridgeHoldingsURL string `toml:"bridge_holdings_url" validate:"omitempty,url"`
}

// Token Standard API

type TokenType string

const (
	TokenTypeLINK TokenType = "LINK"
)

type Registry struct {
	ContractIdentifier
	TokenType   TokenType `toml:"token_type" validate:"required,oneof=LINK"`
	TokenId     string    `toml:"token_id" validate:"required"`
	TokenName   string    `toml:"token_name"`
	TokenSymbol string    `toml:"token_symbol"`
}

type TokenStandardAPIConfig struct {
	Enabled bool `toml:"enabled"`
	// The duration for which to cache a token's totalSupply.
	// Defaults to 10 seconds if not specified.
	SupplyCacheTTL time.Duration       `toml:"supply_cache_ttl"`
	Admin          string              `toml:"admin" validate:"required_if=Enabled true"`
	Registries     map[string]Registry `toml:"registries" validate:"required_if=Enabled true,dive"`
}

// ContractIdentifier uniquely identifies a contract using an InstanceAddress.
// It also contains a PartyID of a party that must be a stakeholder on the contract.
// This party will be used to retrieve contracts from the Active Contract Set, it can be the same party that owns
// the contract, but does not have to be.
type ContractIdentifier struct {
	PartyID         string                    `toml:"party_id" validate:"required"`
	InstanceAddress contracts.InstanceAddress `toml:"instance_address" validate:"required"`
}

func (cfg *Config) Validate() error {
	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := validate.Struct(cfg); err != nil {
		return fmt.Errorf("failed to validate config: %w", err)
	}
	if err := cfg.validateTokenPoolMapKeys(); err != nil {
		return fmt.Errorf("failed to validate config: %w", err)
	}

	return nil
}

func (cfg *Config) validateTokenPoolMapKeys() error {
	for key, pool := range cfg.TokenPoolAPIConfig.TokenPools {
		want := pool.InstanceAddress.Hex()
		if key != want {
			return fmt.Errorf("token_pool_api.token_pools: map key %q must equal instance_address %q", key, want)
		}
	}

	return nil
}

type configTransformer struct{}

func (t configTransformer) Transformer(typ reflect.Type) func(dst, src reflect.Value) error {
	switch typ {
	// Merge doesn't handle arrays gracefully, manually check if an InstanceAddress should override the dest
	case reflect.TypeFor[contracts.InstanceAddress]():
		return func(dst, src reflect.Value) error {
			if !src.IsZero() && dst.CanSet() {
				dst.Set(src)
			}

			return nil
		}
	}

	return nil
}

// Merge merges the in config into cfg and returns cfg.
// Any unexported/unset/zero-value field will be ignored.
// If in is nil, no merge will be performed and cfg will be returned as-is.
//
// Token pool entries are merged separately by contract-address key: mergo cannot merge struct values
// inside maps correctly, so token_pool_api.token_pools uses a manual per-key merge.
func (cfg *Config) Merge(in *Config) (*Config, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is nil")
	}
	if in == nil {
		return cfg, nil
	}

	basePools := maps.Clone(cfg.TokenPoolAPIConfig.TokenPools)
	overlayPools := maps.Clone(in.TokenPoolAPIConfig.TokenPools)
	cfg.TokenPoolAPIConfig.TokenPools = nil

	baseFeeTokens := maps.Clone(cfg.CCIPAPIConfig.FeeTokens)
	overlayFeeTokens := maps.Clone(in.CCIPAPIConfig.FeeTokens)
	cfg.CCIPAPIConfig.FeeTokens = nil

	inMerged := *in
	inMerged.TokenPoolAPIConfig.TokenPools = nil
	inMerged.CCIPAPIConfig.FeeTokens = nil

	if err := mergo.Merge(cfg, &inMerged, mergo.WithOverride, mergo.WithTransformers(configTransformer{})); err != nil {
		return nil, fmt.Errorf("failed to merge config: %w", err)
	}

	mergedPools, err := mergeTokenPoolMaps(basePools, overlayPools)
	if err != nil {
		return nil, err
	}
	if len(mergedPools) == 0 {
		mergedPools = nil
	}
	cfg.TokenPoolAPIConfig.TokenPools = mergedPools

	mergedFeeTokens := mergeFeeTokenMaps(baseFeeTokens, overlayFeeTokens)
	if len(mergedFeeTokens) == 0 {
		mergedFeeTokens = nil
	}
	cfg.CCIPAPIConfig.FeeTokens = mergedFeeTokens

	return cfg, nil
}

func mergeFeeTokenMaps(base, overlay map[string]FeeToken) map[string]FeeToken {
	if len(base) == 0 && len(overlay) == 0 {
		return nil
	}

	out := make(map[string]FeeToken)
	maps.Copy(out, base)
	for k, sv := range overlay {
		if dv, ok := out[k]; ok {
			merged := dv
			if err := mergo.Merge(&merged, &sv, mergo.WithOverride); err != nil {
				// Fall back to the overlay value if merging fails.
				merged = sv
			}
			out[k] = merged
		} else {
			out[k] = sv
		}
	}

	return out
}

func mergeTokenPoolMaps(base, overlay map[string]TokenPool) (map[string]TokenPool, error) {
	out := make(map[string]TokenPool)
	maps.Copy(out, base)
	for k, sv := range overlay {
		if dv, ok := out[k]; ok {
			merged := dv
			if err := mergo.Merge(&merged, &sv, mergo.WithOverride, mergo.WithTransformers(configTransformer{})); err != nil {
				return nil, fmt.Errorf("merge token pool %s: %w", k, err)
			}
			out[k] = merged
		} else {
			out[k] = sv
		}
	}

	return out, nil
}

func Read(configData io.Reader, withDefaults bool) (*Config, error) {
	config := &Config{}
	if withDefaults {
		config = DefaultConfig()
	}

	decoder := toml.NewDecoder(configData)
	if _, err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config file: %w", err)
	}

	return config, nil
}

// ReadAndMerge merges multiple configs in low->high preceding order.
// Later passed readers will take precedence over earlier ones.
func ReadAndMerge(configDatas ...io.Reader) (*Config, error) {
	config := DefaultConfig()

	for i, data := range configDatas {
		// Only the first config should be read with defaults, the rest should override it.
		// Having defaults on the overrides would cause them to override the base config with default values.
		inCfg, err := Read(data, i == 0)
		if err != nil {
			return nil, fmt.Errorf("failed to read config at index %d: %w", i, err)
		}
		config, err = config.Merge(inCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to merge config at index %d: %w", i, err)
		}
	}

	return config, nil
}
