package main

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/send-it/sendit-core/internal/application/usecase"
	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/interfaces/smtpapi"
	"github.com/send-it/sendit-core/internal/modules/apikey"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

func loadTLSConfig(certFile, keyFile string) (*tls.Config, error) {
	if certFile == "" || keyFile == "" {
		return nil, nil
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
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

	tlsCfg, err := loadTLSConfig(cfg.TLSCertPath, cfg.TLSKeyPath)
	if err != nil {
		logger.Error("failed to load SMTP TLS cert/key", "error", err)
		os.Exit(1)
	}

	dataFile := strings.TrimSpace(os.Getenv("SENDIT_DATA_FILE"))
	if dataFile == "" {
		dataFile = strings.TrimSpace(os.Getenv("SENDIT_STATE_FILE"))
	}
	msgStore := messaging.NewPersistentStore(1000, dataFile)

	submitUseCase := usecase.NewSMTPSubmissionUseCase(
		guard.NewHTTPClient(cfg.GuardEngineURL),
		mailer,
		logger,
	).WithQuarantineStore(msgStore)

	srv := smtpapi.NewServer(
		apikey.NewFromEnv(),
		submitUseCase,
		tlsCfg,
		cfg.RequireTLS,
		cfg.MailHostname,
		logger,
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connSem := make(chan struct{}, 512)
	serveConn := func(c net.Conn, implicitTLS bool) {
		select {
		case connSem <- struct{}{}:
			go func() {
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
		"starttls_enabled", tlsCfg != nil,
		"require_tls", cfg.RequireTLS,
	)

	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		serveConn(conn, false)
	}
}
