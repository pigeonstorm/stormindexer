package version

// Version is the current version of stormindexer
const Version = "0.1.0"

// BuildDate can be set at build time using ldflags
var BuildDate = "unknown"

// GitCommit can be set at build time using ldflags
var GitCommit = "unknown"

// GetVersion returns the version string
func GetVersion() string {
	return Version
}

// GetFullVersion returns a detailed version string
func GetFullVersion() string {
	version := Version
	if BuildDate != "unknown" {
		version += " (built " + BuildDate + ")"
	}
	if GitCommit != "unknown" {
		version += " - " + GitCommit[:7]
	}
	return version
}

