package main

import (
	"crypto/tls"
	"log/slog"
	"net"
	"os"

	"github.com/send-it/sendit-core/internal/application/usecase"
	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/interfaces/smtpapi"
	"github.com/send-it/sendit-core/internal/modules/apikey"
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
	cfg := config.LoadSMTPConfig()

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

	submitUseCase := usecase.NewSMTPSubmissionUseCase(
		guard.NewHTTPClient(cfg.GuardEngineURL),
		mailer,
		logger,
	)
	srv := smtpapi.NewServer(
		apikey.NewFromEnv(),
		submitUseCase,
		tlsCfg,
		cfg.RequireTLS,
		cfg.MailHostname,
		logger,
	)

	if cfg.ImplicitTLSAddr != "" && tlsCfg != nil {
		go func() {
			tlsLn, lnErr := tls.Listen("tcp", cfg.ImplicitTLSAddr, tlsCfg)
			if lnErr != nil {
				logger.Error("failed to bind implicit TLS SMTP port", "addr", cfg.ImplicitTLSAddr, "error", lnErr)
				return
			}
			logger.Info("Send-It Go smtp-ingress Implicit TLS (SMTPS) listening", "addr", cfg.ImplicitTLSAddr)
			for {
				c, accErr := tlsLn.Accept()
				if accErr != nil {
					continue
				}
				go srv.HandleConn(c, true)
			}
		}()
	}

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		logger.Error("failed to listen on SMTP address", "addr", cfg.ListenAddr, "error", err)
		os.Exit(1)
	}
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
			continue
		}
		go srv.HandleConn(conn, false)
	}
}
