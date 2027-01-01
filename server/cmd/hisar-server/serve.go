package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tryhisar/hisar/server/internal/api"
	"github.com/tryhisar/hisar/server/internal/store"
)

const shareLinkSweepInterval = 10 * time.Minute

func serve(ctx context.Context, args []string) error {
	flagSet := flag.NewFlagSet("serve", flag.ExitOnError)
	address := flagSet.String("addr", getEnv("HISAR_ADDR", ":8080"), "listen address")
	flagSet.Parse(args)

	database, server, err := setup(ctx)
	if err != nil {
		return err
	}
	defer database.Close()

	setupURL, err := server.PrepareSetup(ctx)
	if err != nil {
		return fmt.Errorf("setup: %w", err)
	}
	if setupURL != "" {
		log.Printf("Open %s to create the first admin.", setupURL)
	}

	go pruneOldRecords(ctx, database, server)
	go deleteExpiredShareLinks(ctx, database, shareLinkSweepInterval)
	go cleanVaultTransitions(ctx, database)
	go server.RunServerUpdates(ctx)
	go server.RunApprovalSweeps(ctx)

	app := server.CreateApp()
	log.Printf("hisar-server %s listening on %s", version, *address)
	return app.Listen(*address, fiber.ListenConfig{
		DisableStartupMessage: true,
		GracefulContext:       ctx,
		ShutdownTimeout:       10 * time.Second,
	})
}

// pruneOldRecords runs once a day with the retention of the moment, so a change from the dashboard applies at the next run.
func pruneOldRecords(ctx context.Context, database *store.Store, server *api.Server) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		retention := server.Settings().Retention
		// The trash first, so the history prune no longer keeps versions of items deleted too long ago.
		if pruned, err := database.PruneTrash(ctx); err != nil {
			log.Printf("prune recently deleted items: %v", err)
		} else if pruned > 0 {
			log.Printf("pruned %d recently deleted items", pruned)
		}
		if pruned, err := database.PruneHistory(ctx, retention.History.Duration()); err != nil {
			log.Printf("prune history: %v", err)
		} else if pruned > 0 {
			log.Printf("pruned %d history entries", pruned)
		}
		if pruned, err := database.PruneIncompleteAttachments(ctx, 24*time.Hour); err != nil {
			log.Printf("prune incomplete attachments: %v", err)
		} else if pruned > 0 {
			log.Printf("pruned %d incomplete attachments", pruned)
		}
		if pruned, err := database.PruneAudit(ctx, retention.Audit.Duration()); err != nil {
			log.Printf("prune audit log: %v", err)
		} else if pruned > 0 {
			log.Printf("pruned %d audit events", pruned)
		}
		if pruned, err := database.PruneExpiredInvitation(ctx, retention.ExpiredInvites.Duration()); err != nil {
			log.Printf("prune expired invitations: %v", err)
		} else if pruned > 0 {
			log.Printf("pruned %d expired invitations", pruned)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func deleteExpiredShareLinks(ctx context.Context, database *store.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if deletedCount, err := database.DeleteExpiredShareLinks(ctx); err != nil && ctx.Err() == nil {
			log.Printf("delete expired share links: %v", err)
		} else if deletedCount > 0 {
			log.Printf("deleted %d expired share links", deletedCount)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
