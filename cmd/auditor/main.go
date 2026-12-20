// Command auditor is the sample-audit-logger binary: it logs every message on the user-audit-logger
// fanout exchange.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/pontiki-ab/gokit/v3/zapx"
	"go.uber.org/zap"

	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/config"
	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/messages"
	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/mq"
)

func main() {
	var cfg config.Common
	fs := flag.NewFlagSet("auditor", flag.ContinueOnError)
	cfg.AddFlags(fs)
	if err := config.Parse(fs, os.Args[1:], os.LookupEnv, &cfg); err != nil {
		fmt.Fprintln(os.Stderr, "auditor:", err)
		os.Exit(1)
	}
	logger := zapx.New(zapx.Options{Level: cfg.LogLevel})
	defer func() { _ = logger.Sync() }()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	queue := messages.SubscriptionQueue(cfg.Workload, messages.ExchangeUserAuditLogger)
	logger.Info("auditor started", zap.String("workload", cfg.Workload), zap.String("queue", queue))

	mq.Consume(ctx, logger, cfg.RabbitMQ.URI(), queue, cfg.Workload, func(_ context.Context, _ string, body []byte) error {
		logger.Info("audit message received", zap.ByteString("message", body))
		return nil
	})
	logger.Info("shutting down")
}
