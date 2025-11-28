package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"github.com/pigeonstorm/stormindexer/internal/indexer"
	"github.com/pigeonstorm/stormindexer/internal/models"
	"github.com/pigeonstorm/stormindexer/internal/notify"
)

var indexCmd = &cobra.Command{
	Use:   "index [path]",
	Short: "Index files in a directory",
	Long: `Index all files in the specified directory. Creates a new index
or updates an existing one if the path was previously indexed.`,
	Args: cobra.MinimumNArgs(1), // Allow at least 1 arg, handle -name manually
	Run: func(cmd *cobra.Command, args []string) {
		var path string
		var name string
		
		// First, try to get name from cobra's flag parser (works for --name and -n)
		name, _ = cmd.Flags().GetString("name")
		
		// Check if cobra parsed -name as -n with value "ame" (cobra treats -name as -n + "ame")
		// In this case, the actual name value is likely the second positional arg
		if name == "ame" && len(args) >= 2 {
			// User probably meant: index /path -name actualname
			// Cobra parsed it as: -n ame, with args = [/path, actualname]
			name = args[1] // Use the second arg as the name
			path = args[0] // First arg is the path
			args = args[:1] // Keep only path in args for validation
		} else if name == "ame" {
			// Just -name without value
			fmt.Fprintf(os.Stderr, "Error: Invalid flag usage. Did you mean --name or -n?\n")
			fmt.Fprintf(os.Stderr, "The flag -name is not recognized. Use --name or -n instead.\n")
			fmt.Fprintf(os.Stderr, "Example: stormindexer index /path --name myindex\n")
			os.Exit(1)
		} else {
			// Normal parsing - get path from args
			if len(args) == 0 {
				fmt.Fprintf(os.Stderr, "Error: Path argument required\n")
				os.Exit(1)
			}
			path = args[0]
			
			// If there are more args after path, it's an error (unless we handled -name above)
			if len(args) > 1 {
				fmt.Fprintf(os.Stderr, "Error: Unexpected argument: %s\n", args[1])
				fmt.Fprintf(os.Stderr, "Use --name or -n flag to specify index name\n")
				fmt.Fprintf(os.Stderr, "Example: stormindexer index %s --name %s\n", path, args[1])
				os.Exit(1)
			}
		}
		
		absPath, err := filepath.Abs(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: Invalid path: %v\n", err)
			os.Exit(1)
		}

		if _, err := os.Stat(absPath); os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "Error: Path does not exist: %s\n", absPath)
			os.Exit(1)
		}

		// Get name from flag if not already set from args
		if name == "" {
			name, _ = cmd.Flags().GetString("name")
		}
		if name == "" {
			name = filepath.Base(absPath)
		}

		disableChecksums, _ := cmd.Flags().GetBool("disable-checksum")
		force, _ := cmd.Flags().GetBool("force")
		
		// Checksums are enabled by default, unless explicitly disabled
		calculateChecksums := !disableChecksums

		// Generate index ID from path and machine ID
		indexID := generateIndexID(absPath)

		// Check if index exists
		existingIndex, err := db.GetIndex(indexID)
		if err == nil && !force {
			fmt.Printf("Index already exists: %s\n", existingIndex.Name)
			fmt.Printf("Use --force to reindex or use 'reindex' command\n")
			os.Exit(0)
		}

		// Create or update index entry
		index := &models.Index{
			ID:        indexID,
			Name:      name,
			RootPath:  absPath,
			CreatedAt: time.Now(),
			MachineID: cfg.MachineID,
		}

		if existingIndex == nil {
			if err := db.CreateIndex(index); err != nil {
				fmt.Fprintf(os.Stderr, "Error creating index: %v\n", err)
				os.Exit(1)
			}
		}

		// Track operation start time
		startTime := time.Now()
		
		// Get drive name for notification
		driveName := getDriveName(absPath)

		// Perform indexing
		idxr := indexer.NewIndexer(db, indexID, absPath)
		indexStats, err := idxr.Index(calculateChecksums)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error indexing: %v\n", err)
			
			// Send failure notification
			runtime := time.Since(startTime)
			notify.SendIndexNotification("Index", false, 0, runtime, driveName, nil, nil)
			os.Exit(1)
		}

		runtime := time.Since(startTime)
		
		// Send success notification with stats
		notify.SendIndexNotification("Index", true, 0, runtime, driveName, nil, indexStats)

		fmt.Printf("\nIndexing completed successfully!\n")
	},
}

var reindexCmd = &cobra.Command{
	Use:   "reindex [index-id|path]",
	Short: "Reindex an existing index",
	Long: `Updates an existing index by scanning for changes, additions, and deletions.
You can specify the index by:
  - Full index ID
  - Partial ID (at least 8 characters)
  - Exact index name
  - Path to the indexed directory

To find indexes, use 'stormindexer list'.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		identifier := args[0]

		// Try to find index by ID, name, or path
		index, err := db.FindIndexByNameOrID(identifier)
		if err != nil {
			// If not found by ID/name, try as a path
			absPath, pathErr := filepath.Abs(identifier)
			if pathErr != nil {
				fmt.Fprintf(os.Stderr, "Error: Index not found: %s\n", identifier)
				fmt.Fprintf(os.Stderr, "You can use:\n")
				fmt.Fprintf(os.Stderr, "  - Full index ID\n")
				fmt.Fprintf(os.Stderr, "  - Partial ID (at least 8 characters)\n")
				fmt.Fprintf(os.Stderr, "  - Exact index name\n")
				fmt.Fprintf(os.Stderr, "  - Path to indexed directory\n")
				fmt.Fprintf(os.Stderr, "\nUse 'stormindexer list' to see available indexes.\n")
				os.Exit(1)
			}

			// Try to find index by path
			indexID := generateIndexID(absPath)
			index, err = db.GetIndex(indexID)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: Index not found for path: %s\n", absPath)
				fmt.Fprintf(os.Stderr, "You can use:\n")
				fmt.Fprintf(os.Stderr, "  - Full index ID\n")
				fmt.Fprintf(os.Stderr, "  - Partial ID (at least 8 characters)\n")
				fmt.Fprintf(os.Stderr, "  - Exact index name\n")
				fmt.Fprintf(os.Stderr, "  - Path to indexed directory\n")
				fmt.Fprintf(os.Stderr, "\nUse 'stormindexer list' to see available indexes.\n")
				os.Exit(1)
			}
		}

		disableChecksums, _ := cmd.Flags().GetBool("disable-checksum")
		
		// Checksums are enabled by default, unless explicitly disabled
		calculateChecksums := !disableChecksums

		// Track operation start time
		startTime := time.Now()
		
		// Get drive name for notification
		driveName := getDriveName(index.RootPath)

		idxr := indexer.NewIndexer(db, index.ID, index.RootPath)
		reindexStats, err := idxr.Reindex(calculateChecksums)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reindexing: %v\n", err)
			
			// Send failure notification
			runtime := time.Since(startTime)
			notify.SendIndexNotification("Reindex", false, 0, runtime, driveName, nil, nil)
			os.Exit(1)
		}

		runtime := time.Since(startTime)
		
		// Send success notification with stats
		notify.SendIndexNotification("Reindex", true, 0, runtime, driveName, reindexStats, nil)

		fmt.Printf("\nReindexing completed successfully!\n")
	},
}

func generateIndexID(path string) string {
	// Generate a unique ID based on machine ID and path
	data := fmt.Sprintf("%s:%s", cfg.MachineID, path)
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:16]) // Use first 16 bytes (32 hex chars)
}

func init() {
	// Add name flag with both short (-n) and long (--name) forms
	nameFlag := indexCmd.Flags().StringP("name", "n", "", "Name for the index")
	_ = nameFlag // Suppress unused variable warning
	
	// Also support -name as an alias by adding it as a separate flag
	// Note: Cobra doesn't natively support single-dash multi-character flags,
	// so users should use --name or -n. But we'll handle -name in the Run function.
	indexCmd.Flags().Bool("disable-checksum", false, "Disable checksum calculation (faster indexing but disables duplicate detection)")
	indexCmd.Flags().BoolP("force", "f", false, "Force reindex even if index exists")

	reindexCmd.Flags().Bool("disable-checksum", false, "Disable checksum calculation")

	rootCmd.AddCommand(indexCmd)
	rootCmd.AddCommand(reindexCmd)
}

