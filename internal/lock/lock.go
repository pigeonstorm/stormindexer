package lock

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// LockFile represents a file-based lock
type LockFile struct {
	path string
	file *os.File
}

// AcquireLock attempts to acquire an exclusive lock on the lock file
// Returns the lock file if successful, or an error if another process is running
func AcquireLock(lockPath string) (*LockFile, error) {
	// Ensure lock directory exists
	lockDir := filepath.Dir(lockPath)
	if err := os.MkdirAll(lockDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create lock directory: %w", err)
	}

	// Try to open/create lock file
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to create lock file: %w", err)
	}

	// Try to acquire exclusive lock (non-blocking)
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		file.Close()
		
		// Lock acquisition failed - check if another process is holding it
		// Try to open the file read-only to check PID
		pidFile, readErr := os.OpenFile(lockPath, os.O_RDONLY, 0644)
		if readErr == nil {
			// Try to acquire a shared lock to see if exclusive lock is held
			flockErr := syscall.Flock(int(pidFile.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
			pidFile.Close()
			
			if flockErr != nil {
				// Exclusive lock is held - read PID
				pidData, readErr := os.ReadFile(lockPath)
				if readErr == nil && len(pidData) > 0 {
					pidStr := string(pidData)
					// Remove newline if present
					pidStr = strings.TrimSpace(pidStr)
					if pid, parseErr := strconv.Atoi(pidStr); parseErr == nil {
						// Check if process is still running
						if isProcessRunning(pid) {
							return nil, fmt.Errorf("another stormindexer process is already running (PID: %d)", pid)
						}
						// Process is dead, remove stale lock
						os.Remove(lockPath)
					}
				}
			}
		}
		
		// Try again after potential stale lock removal
		file, err = os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
		if err != nil {
			return nil, fmt.Errorf("failed to create lock file: %w", err)
		}
		
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err != nil {
			file.Close()
			// Final check - read PID from lock file
			pidData, readErr := os.ReadFile(lockPath)
			if readErr == nil && len(pidData) > 0 {
				pidStr := strings.TrimSpace(string(pidData))
				if pid, parseErr := strconv.Atoi(pidStr); parseErr == nil {
					if isProcessRunning(pid) {
						return nil, fmt.Errorf("another stormindexer process is already running (PID: %d)", pid)
					}
				}
			}
			return nil, fmt.Errorf("failed to acquire lock: another process may be running")
		}
	}

	// Write current PID to lock file
	pid := os.Getpid()
	if _, err := file.WriteAt([]byte(fmt.Sprintf("%d\n", pid)), 0); err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to write PID to lock file: %w", err)
	}
	
	// Truncate file to remove any old content
	if err := file.Truncate(int64(len(fmt.Sprintf("%d\n", pid)))); err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to truncate lock file: %w", err)
	}

	return &LockFile{
		path: lockPath,
		file: file,
	}, nil
}

// Release releases the lock and removes the lock file
func (lf *LockFile) Release() error {
	if lf.file == nil {
		return nil
	}

	// Release the file lock
	syscall.Flock(int(lf.file.Fd()), syscall.LOCK_UN)
	
	// Close the file
	if err := lf.file.Close(); err != nil {
		return err
	}

	// Remove the lock file
	if err := os.Remove(lf.path); err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}

// isProcessRunning checks if a process with the given PID is running
func isProcessRunning(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	
	// On Unix systems, sending signal 0 checks if process exists
	err = process.Signal(syscall.Signal(0))
	return err == nil
}

