package postgres

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type TLSOptions struct {
	CAFile          string
	ServerName      string
	CertificateFile string
	KeyFile         string
}

type Options struct {
	MaxOpenConnections    int
	MaxIdleConnections    int
	ConnectionMaxLifetime time.Duration
	ConnectionMaxIdleTime time.Duration
	AllowInsecure         bool
	TLS                   TLSOptions
}

func Open(ctx context.Context, dsn string, opts Options) (*pgxpool.Pool, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return nil, errors.New("PostgreSQL DSN is required")
	}
	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		return nil, errors.New("PostgreSQL DSN must start with postgres:// or postgresql://")
	}
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse PostgreSQL DSN: %w", err)
	}
	if opts.MaxOpenConnections > 0 {
		poolCfg.MaxConns = int32(opts.MaxOpenConnections)
	}
	if opts.MaxIdleConnections > 0 {
		poolCfg.MinConns = int32(min(opts.MaxIdleConnections, int(poolCfg.MaxConns)))
	}
	if opts.ConnectionMaxLifetime > 0 {
		poolCfg.MaxConnLifetime = opts.ConnectionMaxLifetime
	}
	if opts.ConnectionMaxIdleTime > 0 {
		poolCfg.MaxConnIdleTime = opts.ConnectionMaxIdleTime
	}
	if !opts.AllowInsecure || opts.TLS.CAFile != "" || opts.TLS.CertificateFile != "" {
		tlsCfg, tlsErr := buildTLSConfig(opts.TLS)
		if tlsErr != nil {
			return nil, tlsErr
		}
		if tlsCfg != nil {
			poolCfg.ConnConfig.TLSConfig = tlsCfg
		}
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}
	return pool, nil
}

func buildTLSConfig(opts TLSOptions) (*tls.Config, error) {
	if opts.CAFile == "" && opts.CertificateFile == "" && opts.KeyFile == "" && opts.ServerName == "" {
		return nil, nil
	}
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: opts.ServerName,
	}
	if opts.CAFile != "" {
		pemBytes, err := os.ReadFile(opts.CAFile)
		if err != nil {
			return nil, fmt.Errorf("read PostgreSQL TLS CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, errors.New("invalid PostgreSQL TLS CA certificate")
		}
		cfg.RootCAs = pool
	}
	if opts.CertificateFile != "" || opts.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(opts.CertificateFile, opts.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load PostgreSQL TLS client keypair: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}
