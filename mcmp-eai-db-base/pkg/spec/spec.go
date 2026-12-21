// Package spec centralizes everything that is database-type specific. The
// generic processing pipeline lives in mcmp-eai-db-base/pkg/processor; a DB
// EAI only contributes a Spec.
package spec

import (
	"context"
	"fmt"
	"net"
	"reflect"
	"strconv"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
)

// Credentials holds the connection credentials shared by every database type.
type Credentials struct {
	User     string `mapstructure:"User"`
	Password string `mapstructure:"Password"`
	Port     int    `mapstructure:"Port"`
}

// HostPort renders "<fqdn>:<port>" for DSN construction. net.JoinHostPort
// brackets IPv6 literals, which a plain "%s:%d" format would break.
func HostPort(creds Credentials, server processor.Server) string {
	return net.JoinHostPort(server.FQDN, strconv.Itoa(creds.Port))
}

// Config is the [PROCESSOR] section of every database EAI. Credentials are
// squashed so the TOML stays flat: User/Password/Port.
type Config struct {
	WorkerCount      int `mapstructure:"WorkerCount"`
	QueryConcurrency int `mapstructure:"QueryConcurrency"`
	Credentials      `mapstructure:",squash"`
}

// Validate rejects configuration that would otherwise fail only once the first
// database connection is opened.
func (c Config) Validate(defaultPort int) error {
	if strings.TrimSpace(c.User) == "" {
		return fmt.Errorf("User is required")
	}
	if c.Password == "" {
		return fmt.Errorf("Password is required")
	}
	if c.Port < 0 || c.Port > 65535 {
		return fmt.Errorf("Port must be between 0 and 65535 (0 selects the default %d)", defaultPort)
	}
	if c.WorkerCount < 0 {
		return fmt.Errorf("WorkerCount must not be negative")
	}
	if c.QueryConcurrency < 0 {
		return fmt.Errorf("QueryConcurrency must not be negative")
	}
	return nil
}

// DatabaseServerProvider lists the servers delivered by the MCMP discovery
// backend.
type DatabaseServerProvider interface {
	GetAllDatabaseServers(ctx context.Context) ([]mcmp.DatabaseServer, error)
}

// Spec describes a database type. ResolveServers is nil for all types except
// Oracle, which rewrites the raw discovery result (host + SID) into connection
// targets (one per PDB).
type Spec struct {
	Name           string
	DriverName     string
	DefaultPort    int
	BuildDSN       func(creds Credentials, server processor.Server) string
	Queries        []processor.NamedQuery
	ResolveServers func(
		ctx context.Context,
		logger logging.Logger,
		creds Credentials,
		servers []mcmp.DatabaseServer,
	) ([]processor.Server, error)
}

// dialect adapts a Spec to the processor.Dialect interface.
type dialect struct {
	name       string
	driverName string
	dsn        func(processor.Server) string
	queries    []processor.NamedQuery
}

func (d dialect) Name() string                    { return d.name }
func (d dialect) DriverName() string              { return d.driverName }
func (d dialect) DSN(s processor.Server) string   { return d.dsn(s) }
func (d dialect) Queries() []processor.NamedQuery { return d.queries }

// NewProcessor wires a Spec into the generic processor pipeline.
func NewProcessor(
	sp Spec,
	cfg Config,
	provider DatabaseServerProvider,
	logger logging.Logger,
) (*processor.Processor, error) {
	if isNilProvider(provider) {
		return nil, processor.ErrNilProvider
	}

	// The resolver hooks log, and processor.NewProcessor only replaces a nil logger
	// for itself; guard here so an adapter's ResolveServers cannot panic.
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}

	creds := cfg.Credentials
	if creds.Port == 0 {
		creds.Port = sp.DefaultPort
	}

	servers := processor.ServerProviderFunc(func(ctx context.Context) ([]processor.Server, error) {
		list, err := provider.GetAllDatabaseServers(ctx)
		if err != nil {
			return nil, err
		}
		if sp.ResolveServers != nil {
			return sp.ResolveServers(ctx, logger, creds, list)
		}
		out := make([]processor.Server, 0, len(list))
		for _, s := range list {
			out = append(out, processor.Server{FQDN: s.FQDN, SID: s.SID, PDB: s.PDB})
		}
		return out, nil
	})

	return processor.NewProcessor(
		servers,
		dialect{
			name:       sp.Name,
			driverName: sp.DriverName,
			dsn:        func(s processor.Server) string { return sp.BuildDSN(creds, s) },
			queries:    sp.Queries,
		},
		logger,
		processor.Config{
			WorkerCount:      cfg.WorkerCount,
			QueryConcurrency: cfg.QueryConcurrency,
		},
	)
}

// isNilProvider reports whether provider is unusable, including the typed nil case:
// a nil *mcmp.Client converted to DatabaseServerProvider is not == nil, so a plain
// interface comparison would let it through and it would only fail on the first
// discovery call (nil pointer dereference at runtime instead of a config error).
//
// IsNil panics for non-nilable kinds, hence the switch rather than a blanket call.
// Every other kind is a usable value (e.g. a struct with value receivers) and is
// therefore not nil.
func isNilProvider(provider DatabaseServerProvider) bool {
	if provider == nil {
		return true
	}
	v := reflect.ValueOf(provider)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
