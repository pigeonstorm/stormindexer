package cmd

import (
	"fmt"
	"os"
	"regexp"

	"github.com/spf13/cobra"
	json5 "github.com/yosuke-furukawa/json5/encoding/json5"
	"github.com/victor/stormindexer/internal/sync"
)

// removeQuotesFromKeys removes quotes from JSON5 keys that are valid identifiers
func removeQuotesFromKeys(jsonData []byte) []byte {
	// Pattern to match quoted keys that are valid identifiers: "key":
	// Valid identifier: starts with letter/underscore, followed by letters/digits/underscore
	re := regexp.MustCompile(`"([a-zA-Z_][a-zA-Z0-9_]*)"\s*:`)
	result := re.ReplaceAll(jsonData, []byte("$1:"))
	return result
}

var syncCmd = &cobra.Command{
	Use:   "sync [source-index-id] [target-index-id]",
	Short: "Sync files between indexes",
	Long: `Compare and sync files between two indexes. Shows differences
and optionally syncs files from source to target.`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		sourceIndexID := args[0]
		targetIndexID := args[1]

		// Verify indexes exist
		sourceIndex, err := db.GetIndex(sourceIndexID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: Source index not found: %s\n", sourceIndexID)
			os.Exit(1)
		}

		targetIndex, err := db.GetIndex(targetIndexID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: Target index not found: %s\n", targetIndexID)
			os.Exit(1)
		}

		dryRun, _ := cmd.Flags().GetBool("dry-run")
		deleteExtra, _ := cmd.Flags().GetBool("delete")

		syncer := sync.NewSyncer(db)
		result, err := syncer.CompareIndexes(sourceIndexID, targetIndexID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error comparing indexes: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("\n=== Sync Comparison ===\n")
		fmt.Printf("Source: %s (%s)\n", sourceIndex.Name, sourceIndex.RootPath)
		fmt.Printf("Target: %s (%s)\n", targetIndex.Name, targetIndex.RootPath)
		fmt.Printf("\nNew files: %d\n", len(result.NewFiles))
		fmt.Printf("Updated files: %d\n", len(result.UpdatedFiles))
		fmt.Printf("Deleted files: %d\n", len(result.DeletedFiles))
		fmt.Printf("Duplicate files: %d\n", len(result.DuplicateFiles))

		if len(result.NewFiles) > 0 {
			fmt.Printf("\nNew files:\n")
			for _, file := range result.NewFiles[:min(10, len(result.NewFiles))] {
				fmt.Printf("  + %s (%s)\n", file.RelativePath, formatBytes(file.Size))
			}
			if len(result.NewFiles) > 10 {
				fmt.Printf("  ... and %d more\n", len(result.NewFiles)-10)
			}
		}

		if len(result.UpdatedFiles) > 0 {
			fmt.Printf("\nUpdated files:\n")
			for _, file := range result.UpdatedFiles[:min(10, len(result.UpdatedFiles))] {
				fmt.Printf("  ~ %s\n", file.RelativePath)
			}
			if len(result.UpdatedFiles) > 10 {
				fmt.Printf("  ... and %d more\n", len(result.UpdatedFiles)-10)
			}
		}

		if len(result.DeletedFiles) > 0 {
			fmt.Printf("\nDeleted files:\n")
			for _, file := range result.DeletedFiles[:min(10, len(result.DeletedFiles))] {
				fmt.Printf("  - %s\n", file.RelativePath)
			}
			if len(result.DeletedFiles) > 10 {
				fmt.Printf("  ... and %d more\n", len(result.DeletedFiles)-10)
			}
		}

		if !dryRun {
			// Perform actual sync using rsync
			if err := syncer.SyncToIndex(sourceIndexID, targetIndexID, targetIndex.RootPath, false, deleteExtra); err != nil {
				fmt.Fprintf(os.Stderr, "Error syncing: %v\n", err)
				os.Exit(1)
			}
		} else {
			fmt.Printf("\n[DRY RUN] No changes made. Remove --dry-run to sync.\n")
		}
	},
}

var compareCmd = &cobra.Command{
	Use:   "compare [index-id-1] [index-id-2]",
	Short: "Compare two indexes",
	Long:  `Compare two indexes and show differences without syncing.`,
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		indexID1 := args[0]
		indexID2 := args[1]

		syncer := sync.NewSyncer(db)
		result, err := syncer.CompareIndexes(indexID1, indexID2)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error comparing indexes: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("\n=== Comparison Results ===\n")
		fmt.Printf("Files in index 1 but not in index 2: %d\n", len(result.NewFiles))
		fmt.Printf("Files in index 2 but not in index 1: %d\n", len(result.DeletedFiles))
		fmt.Printf("Files that differ: %d\n", len(result.UpdatedFiles))
	},
}

var duplicatesCmd = &cobra.Command{
	Use:   "duplicates",
	Short: "Find duplicate files across all indexes",
	Long:  `Find files with identical checksums across all indexed locations.`,
	Run: func(cmd *cobra.Command, args []string) {
		syncer := sync.NewSyncer(db)
		duplicates, err := syncer.FindDuplicates()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error finding duplicates: %v\n", err)
			os.Exit(1)
		}

		limit, _ := cmd.Flags().GetInt("limit")
		save, _ := cmd.Flags().GetBool("save")

		// Prepare data structure for JSON5 output
		type DuplicateSet struct {
			Checksum string                   `json:"checksum"`
			Count    int                      `json:"count"`
			Files    []map[string]interface{} `json:"files"`
		}

		type DuplicatesOutput struct {
			TotalSets int            `json:"total_sets"`
			Sets      []DuplicateSet `json:"sets"`
			Limited   bool           `json:"limited,omitempty"`
			MoreCount int            `json:"more_count,omitempty"`
		}

		if len(duplicates) == 0 {
			msg := "No duplicate files found."
			fmt.Println(msg)
			
			if save {
				outputFile := "duplicates.json5"
				output := DuplicatesOutput{
					TotalSets: 0,
					Sets:      []DuplicateSet{},
				}
				
				data, err := json5.MarshalIndent(output, "", "  ")
				if err != nil {
					fmt.Fprintf(os.Stderr, "Error encoding JSON5: %v\n", err)
					os.Exit(1)
				}
				
				// Remove quotes from keys that are valid identifiers
				data = removeQuotesFromKeys(data)
				
				if err := os.WriteFile(outputFile, data, 0644); err != nil {
					fmt.Fprintf(os.Stderr, "Error writing output file: %v\n", err)
					os.Exit(1)
				}
				fmt.Printf("Results saved to %s\n", outputFile)
			}
			return
		}

		// Build output structure
		totalSets := len(duplicates)
		var sets []DuplicateSet
		count := 0
		moreCount := 0

		for checksum, files := range duplicates {
			if limit > 0 && count >= limit {
				moreCount = totalSets - count
				break
			}

			fileList := make([]map[string]interface{}, 0, len(files))
			for _, file := range files {
				fileMap := map[string]interface{}{
					"path":          file.Path,
					"relative_path":  file.RelativePath,
					"size":          file.Size,
					"mod_time":      file.ModTime.Format("2006-01-02T15:04:05Z07:00"),
					"checksum":       file.Checksum,
					"index_id":       file.IndexID,
					"last_scanned":   file.LastScanned.Format("2006-01-02T15:04:05Z07:00"),
					"is_directory":   file.IsDirectory,
				}
				fileList = append(fileList, fileMap)
			}

			sets = append(sets, DuplicateSet{
				Checksum: checksum,
				Count:    len(files),
				Files:    fileList,
			})
			count++
		}

		output := DuplicatesOutput{
			TotalSets: totalSets,
			Sets:      sets,
		}
		if limit > 0 && moreCount > 0 {
			output.Limited = true
			output.MoreCount = moreCount
		}

		// Display to stdout
		fmt.Printf("Found %d sets of duplicate files:\n\n", totalSets)
		for _, set := range sets {
			fmt.Printf("Checksum: %s... (%d copies)\n", set.Checksum[:12], set.Count)
			for _, file := range set.Files {
				fmt.Printf("  - %s [%s]\n", file["path"], file["index_id"].(string)[:12])
			}
			fmt.Println()
		}
		if moreCount > 0 {
			fmt.Printf("... and %d more duplicate sets\n", moreCount)
		}

		// Save to JSON5 file if requested
		if save {
			outputFile := "duplicates.json5"
			data, err := json5.MarshalIndent(output, "", "  ")
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error encoding JSON5: %v\n", err)
				os.Exit(1)
			}
			
			// Remove quotes from keys that are valid identifiers
			data = removeQuotesFromKeys(data)
			
			if err := os.WriteFile(outputFile, data, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "Error writing output file: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Results saved to %s\n", outputFile)
		}
	},
}

func init() {
	syncCmd.Flags().BoolP("dry-run", "d", false, "Show what would be synced without making changes")
	syncCmd.Flags().Bool("delete", false, "Delete files in target that don't exist in source (use with caution)")

	duplicatesCmd.Flags().IntP("limit", "l", 0, "Limit the number of duplicate sets to display (0 = no limit)")
	duplicatesCmd.Flags().Bool("save", false, "Save results to duplicates.json5 file in JSON5 format")

	rootCmd.AddCommand(syncCmd)
	rootCmd.AddCommand(compareCmd)
	rootCmd.AddCommand(duplicatesCmd)
}

