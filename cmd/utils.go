package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// getDriveName extracts the drive/volume name from a file path
// On macOS, it attempts to get the actual volume label, otherwise falls back to volume name
func getDriveName(path string) string {
	if runtime.GOOS != "darwin" {
		// For non-macOS, just return the volume name
		vol := filepath.VolumeName(path)
		if vol == "" {
			return filepath.Dir(path)
		}
		return vol
	}

	// On macOS, try to get the actual volume label using osascript
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}

	// Find the mount point by walking up the directory tree
	mountPoint := absPath
	for {
		parent := filepath.Dir(mountPoint)
		if parent == mountPoint || parent == "/" {
			break
		}
		mountPoint = parent
	}

	// Try to get the actual volume label using osascript
	// Use the mount point path directly
	script := fmt.Sprintf(`tell application "System Events" to get name of disk "%s"`, mountPoint)
	cmd := exec.Command("osascript", "-e", script)
	cmd.Stderr = os.Stderr // Suppress error output
	output, err := cmd.Output()
	if err == nil && len(output) > 0 {
		label := strings.TrimSpace(string(output))
		if label != "" && !strings.Contains(label, "error") {
			return label
		}
	}

	// Fallback: use volume name or path base
	if mountPoint == "/" {
		return "Macintosh HD"
	}
	// Extract volume name from path like "/Volumes/MyDrive"
	if strings.HasPrefix(mountPoint, "/Volumes/") {
		return filepath.Base(mountPoint)
	}
	return filepath.Base(mountPoint)
}

