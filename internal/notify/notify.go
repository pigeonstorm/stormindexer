package notify

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/pigeonstorm/stormindexer/internal/indexer"
)

// Notification represents a notification to be sent
type Notification struct {
	Title    string
	Message  string
	Subtitle string
}

// SendNotification sends a macOS notification using osascript
// Attempts to use app bundle with logo for custom icon, falls back to standard notification
func SendNotification(title, message, subtitle string) error {
	// Only send notifications on macOS
	if runtime.GOOS != "darwin" {
		return nil
	}

	// Escape special characters for AppleScript
	escapedTitle := escapeAppleScript(title)
	escapedMessage := escapeAppleScript(message)
	escapedSubtitle := escapeAppleScript(subtitle)

	// Try to create app bundle with logo for custom icon
	appBundlePath := createNotificationAppBundle()
	defer func() {
		if appBundlePath != "" {
			os.RemoveAll(appBundlePath)
		}
	}()

	// Build AppleScript command
	// Note: macOS will use the app bundle's icon if the notification comes from it
	script := fmt.Sprintf(`display notification "%s" with title "%s" subtitle "%s"`, 
		escapedMessage, escapedTitle, escapedSubtitle)

	cmd := exec.Command("osascript", "-e", script)
	cmd.Stderr = os.Stderr
	
	// If we created an app bundle, try to register it (may help with icon)
	if appBundlePath != "" {
		// Register with LaunchServices in background (don't wait for it)
		go func() {
			exec.Command("/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-f", appBundlePath).Run()
		}()
	}
	
	return cmd.Run()
}

// createNotificationAppBundle creates a minimal app bundle with logo for notification icon
func createNotificationAppBundle() string {
	logoPath := FindLogoPath()
	if logoPath == "" {
		return ""
	}

	// Create temporary app bundle
	tmpDir := os.TempDir()
	appName := fmt.Sprintf("StormIndexer-%d.app", time.Now().UnixNano())
	appPath := filepath.Join(tmpDir, appName)
	
	contentsPath := filepath.Join(appPath, "Contents")
	macOSPath := filepath.Join(contentsPath, "MacOS")
	resourcesPath := filepath.Join(contentsPath, "Resources")
	
	if err := os.MkdirAll(macOSPath, 0755); err != nil {
		return ""
	}
	if err := os.MkdirAll(resourcesPath, 0755); err != nil {
		return ""
	}

	// Copy logo to Resources
	iconDest := filepath.Join(resourcesPath, "logo.svg")
	if err := copyFile(logoPath, iconDest); err != nil {
		os.RemoveAll(appPath)
		return ""
	}

	// Create minimal Info.plist
	infoPlist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleExecutable</key>
	<string>stormindexer</string>
	<key>CFBundleIdentifier</key>
	<string>com.stormindexer.notify</string>
	<key>CFBundleName</key>
	<string>StormIndexer</string>
</dict>
</plist>`
	
	infoPlistPath := filepath.Join(contentsPath, "Info.plist")
	if err := os.WriteFile(infoPlistPath, []byte(infoPlist), 0644); err != nil {
		os.RemoveAll(appPath)
		return ""
	}

	// Create minimal executable
	execPath := filepath.Join(macOSPath, "stormindexer")
	if err := os.WriteFile(execPath, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		os.RemoveAll(appPath)
		return ""
	}

	return appPath
}

// copyFile copies a file from src to dst
func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}



// FindLogoPath searches for the logo file in common locations
// This can be used for app bundling or other purposes that need the logo path
func FindLogoPath() string {
	logoFiles := []string{"logo.svg", "logo-icon.svg", "logo-simple.svg"}
	
	// First, try to find logo in current working directory
	wd, err := os.Getwd()
	if err == nil {
		for _, logoFile := range logoFiles {
			path := filepath.Join(wd, logoFile)
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	
	// Try to find logo relative to executable
	if execPath, err := os.Executable(); err == nil {
		execDir := filepath.Dir(execPath)
		for _, logoFile := range logoFiles {
			path := filepath.Join(execDir, logoFile)
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	
	return ""
}

// SendIndexNotification sends a notification for index/reindex operations
// reindexStats can be nil for index operations or when operation fails
// indexStats can be nil for reindex operations or when operation fails
func SendIndexNotification(operation string, success bool, fileCount int64, runtime time.Duration, driveName string, reindexStats *indexer.ReindexStats, indexStats *indexer.IndexStats) error {
	if !success {
		title := fmt.Sprintf("%s ✗ Fail", operation)
		message := fmt.Sprintf("Failed after %s", formatDuration(runtime))
		subtitle := driveName
		return SendNotification(title, message, subtitle)
	}

	// Format runtime
	runtimeStr := formatDuration(runtime)

	var title, message string
	if operation == "Reindex" && reindexStats != nil {
		// Match console output: "✓ Reindexing complete: 0 added, 0 updated, 0 removed (completed in 144ms)"
		title = "✓ Reindexing complete"
		message = fmt.Sprintf("%d added, %d updated, %d removed (completed in %s)",
			reindexStats.Added, reindexStats.Updated, reindexStats.Removed, runtimeStr)
	} else if operation == "Index" && indexStats != nil {
		// Match console output: "✓ Indexing complete: 2 files, 1 directories, 1.7 KB total size (completed in 2ms)"
		title = "✓ Indexing complete"
		dirStr := "directories"
		if indexStats.Directories == 1 {
			dirStr = "directory"
		}
		fileStr := "files"
		if indexStats.Files == 1 {
			fileStr = "file"
		}
		message = fmt.Sprintf("%d %s, %d %s, %s total size (completed in %s)",
			indexStats.Files, fileStr, indexStats.Directories, dirStr, formatBytes(indexStats.TotalSize), runtimeStr)
	} else {
		// Fallback for when stats are not available
		title = fmt.Sprintf("✓ %s complete", operation)
		fileCountStr := fmt.Sprintf("%d files", fileCount)
		if fileCount == 1 {
			fileCountStr = "1 file"
		}
		message = fmt.Sprintf("%s (completed in %s)", fileCountStr, runtimeStr)
	}

	subtitle := driveName
	return SendNotification(title, message, subtitle)
}

// escapeAppleScript escapes special characters for AppleScript strings
func escapeAppleScript(s string) string {
	// Replace backslashes and quotes
	result := ""
	for _, r := range s {
		switch r {
		case '\\':
			result += "\\\\"
		case '"':
			result += "\\\""
		case '\n':
			result += "\\n"
		case '\r':
			result += "\\r"
		default:
			result += string(r)
		}
	}
	return result
}

// formatDuration formats a duration in a human-readable way
func formatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	minutes := int(d.Minutes())
	seconds := int(d.Seconds()) % 60
	if minutes < 60 {
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	hours := minutes / 60
	minutes = minutes % 60
	return fmt.Sprintf("%dh %dm %ds", hours, minutes, seconds)
}

// formatBytes formats a byte count in a human-readable way (matches indexer.formatBytes)
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

