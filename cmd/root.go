package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/pigeonstorm/stormindexer/internal/config"
	"github.com/pigeonstorm/stormindexer/internal/database"
	"github.com/pigeonstorm/stormindexer/internal/lock"
)

var cfg *config.Config
var db *database.DB
var appLock *lock.LockFile

var rootCmd = &cobra.Command{
	Use:   "stormindexer",
	Short: "A powerful file indexing and syncing tool",
	Long: `StormIndexer is a tool for indexing files across multiple disks,
machines, and external drives. It tracks file metadata, calculates checksums,
and enables synchronization between different locations.

Version: 0.1.0`,
	Version: "0.1.0",
}

func init() {
	cobra.OnInitialize(initConfig, initLock, initDB)
}

func initConfig() {
	var err error
	cfg, err = config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}
}

func initLock() {
	// Create lock file in the same directory as the database file
	// e.g., if database is at /path/to/.stormindexer.db,
	//       lock file will be at /path/to/.stormindexer.lock
	dbDir := filepath.Dir(cfg.DatabasePath)
	lockPath := filepath.Join(dbDir, ".stormindexer.lock")

	var err error
	appLock, err = lock.AcquireLock(lockPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		fmt.Fprintf(os.Stderr, "\nCannot run multiple stormindexer processes simultaneously.\n")
		fmt.Fprintf(os.Stderr, "Please wait for the other process to finish or remove the lock file:\n")
		fmt.Fprintf(os.Stderr, "  %s\n", lockPath)
		os.Exit(1)
	}

	// Set up signal handlers to release lock on interrupt
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		Cleanup()
		os.Exit(1)
	}()
}

func initDB() {
	var err error
	db, err = database.NewDB(cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing database: %v\n", err)
		Cleanup()
		os.Exit(1)
	}
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		Cleanup()
		os.Exit(1)
	}
}

func Cleanup() {
	if db != nil {
		db.Close()
	}
	if appLock != nil {
		appLock.Release()
	}
}

