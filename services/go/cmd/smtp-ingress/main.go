package main

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/send-it/sendit-core/internal/application/usecase"
	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/infrastructure/platform"
	"github.com/send-it/sendit-core/internal/interfaces/smtpapi"
	"github.com/send-it/sendit-core/internal/modules/apikey"
	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/domainonboarding"
	"github.com/send-it/sendit-core/internal/modules/governance"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

// certReloader implements zero-downtime TLS certificate hot-reloading (e.g. Certbot renewal) via GetCertificate.
type certReloader struct {
	mu          sync.RWMutex
	certFile    string
	keyFile     string
	cert        *tls.Certificate
	certModTime time.Time
	lastCheck   time.Time
	logger      *slog.Logger
}

func newCertReloader(certFile, keyFile string, logger *slog.Logger) (*certReloader, error) {
	if certFile == "" || keyFile == "" {
		return nil, nil
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	var modTime time.Time
	if fi, err := os.Stat(certFile); err == nil {
		modTime = fi.ModTime()
	}
	return &certReloader{
		certFile:    certFile,
		keyFile:     keyFile,
		cert:        &cert,
		certModTime: modTime,
		lastCheck:   time.Now(),
		logger:      logger,
	}, nil
}

func (r *certReloader) getCertificate(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mu.RLock()
	needCheck := time.Since(r.lastCheck) > 60*time.Second
	cur := r.cert
	r.mu.RUnlock()
	if !needCheck {
		return cur, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastCheck = time.Now()
	if fi, err := os.Stat(r.certFile); err == nil && fi.ModTime().After(r.certModTime) {
		if updated, loadErr := tls.LoadX509KeyPair(r.certFile, r.keyFile); loadErr == nil {
			r.cert = &updated
			r.certModTime = fi.ModTime()
			if r.logger != nil {
				r.logger.Info("hot-reloaded SMTP TLS certificate", "cert_file", r.certFile)
			}
		}
	}
	return r.cert, nil
}

func loadTLSConfig(certFile, keyFile string, logger *slog.Logger) (*tls.Config, error) {
	reloader, err := newCertReloader(certFile, keyFile, logger)
	if err != nil || reloader == nil {
		return nil, err
	}
	return &tls.Config{
		GetCertificate: reloader.getCertificate,
		MinVersion:     tls.VersionTLS12,
	}, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.LoadSMTPConfig()
	if err != nil {
		logger.Error("smtp-ingress configuration validation failed", "error", err)
		os.Exit(1)
	}

	mailer, err := mta.NewFromEnv()
	if err != nil {
		logger.Error("failed to initialize native linux mail driver", "error", err)
		os.Exit(1)
	}

	tlsCfg, err := loadTLSConfig(cfg.TLSCertPath, cfg.TLSKeyPath, logger)
	if err != nil {
		logger.Error("failed to load SMTP TLS cert/key", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Bootstrap shared production persistence, Valkey GCRA + Pub/Sub sync, NATS JetStream, and ClickHouse OLAP.
	rt := platform.Bootstrap(ctx, cfg.DataStoresConfig, logger)
	defer rt.Close()

	apiKeyStore := apikey.NewFromEnv()
	msgStore := messaging.NewMemoryStore(1000)
	govMgr := governance.NewManager()
	domainsMgr := domainonboarding.NewManager()
	billingMgr := billing.NewManager()

	apiKeyStore.AttachBackend(ctx, rt.Backend)
	msgStore.AttachBackend(ctx, rt.Backend)
	govMgr.AttachBackend(ctx, rt.Backend)
	domainsMgr.AttachBackend(ctx, rt.Backend)
	billingMgr.AttachBackend(ctx, rt.Backend)
	mailer.SetDKIMKeyResolver(domainsMgr.GetDKIMSigner)

	// Subscribe to Valkey state invalidations so keys/killswitches/domains/freezes updated in ingest-api sync live.
	if rt.Valkey != nil {
		rt.Valkey.SubscribeStateChanges(ctx, func(ns string) {
			syncCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			switch ns {
			case "apikeys":
				_ = apiKeyStore.ReloadFromBackend(syncCtx)
			case "messaging":
				_ = msgStore.ReloadFromBackend(syncCtx)
			case "governance":
				_ = govMgr.ReloadFromBackend(syncCtx)
			case "domains":
				_ = domainsMgr.ReloadFromBackend(syncCtx)
			case "billing":
				_ = billingMgr.ReloadFromBackend(syncCtx)
			}
		})
	}

	submitUseCase := usecase.NewSMTPSubmissionUseCase(
		guard.NewHTTPClient(cfg.GuardEngineURL),
		mailer,
		logger,
	).WithMessageStore(msgStore).
		WithGovernance(govMgr).
		WithLimiter(rt.Limiter).
		WithDomains(domainsMgr, cfg.EnforceDomainApproval).
		WithBilling(billingMgr).
		WithEventBus(rt.Bus).
		WithAnalytics(rt.Analytics)

	srv := smtpapi.NewServer(
		apiKeyStore,
		submitUseCase,
		tlsCfg,
		cfg.RequireTLS,
		cfg.MailHostname,
		logger,
	)

	connSem := make(chan struct{}, 512)
	var activeWG sync.WaitGroup
	serveConn := func(c net.Conn, implicitTLS bool) {
		select {
		case connSem <- struct{}{}:
			activeWG.Add(1)
			go func() {
				defer activeWG.Done()
				defer func() { <-connSem }()
				srv.HandleConn(c, implicitTLS)
			}()
		default:
			_, _ = c.Write([]byte("421 4.3.2 Too many concurrent SMTP connections, retry later\r\n"))
			_ = c.Close()
		}
	}

	var tlsLn net.Listener
	if cfg.ImplicitTLSAddr != "" && tlsCfg != nil {
		var lnErr error
		tlsLn, lnErr = tls.Listen("tcp", cfg.ImplicitTLSAddr, tlsCfg)
		if lnErr != nil {
			logger.Error("failed to bind implicit TLS SMTP port", "addr", cfg.ImplicitTLSAddr, "error", lnErr)
			os.Exit(1)
		}
		go func() {
			logger.Info("Send-It Go smtp-ingress Implicit TLS (SMTPS) listening", "addr", cfg.ImplicitTLSAddr)
			for {
				c, accErr := tlsLn.Accept()
				if accErr != nil {
					if ctx.Err() != nil {
						return
					}
					time.Sleep(50 * time.Millisecond)
					continue
				}
				serveConn(c, true)
			}
		}()
	}

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		logger.Error("failed to listen on SMTP address", "addr", cfg.ListenAddr, "error", err)
		os.Exit(1)
	}
	go func() {
		<-ctx.Done()
		logger.Info("shutting down smtp-ingress gracefully")
		_ = ln.Close()
		if tlsLn != nil {
			_ = tlsLn.Close()
		}
	}()

	logger.Info("Send-It Go smtp-ingress listening",
		"addr", cfg.ListenAddr,
		"guard_url", cfg.GuardEngineURL,
		"mail_driver", mailer.Driver(),
		"state_backend", rt.Backend.BackendName(),
		"starttls_enabled", tlsCfg != nil,
		"require_tls", cfg.RequireTLS,
	)

	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			if ctx.Err() != nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		serveConn(conn, false)
	}

	// Drain in-flight SMTP connections and flush durable state before exit.
	drainDone := make(chan struct{})
	go func() {
		activeWG.Wait()
		close(drainDone)
	}()
	select {
	case <-drainDone:
	case <-time.After(10 * time.Second):
	}
	flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = msgStore.Flush(flushCtx)
	_ = billingMgr.Flush(flushCtx)
}
