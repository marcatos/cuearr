package domain

import "strings"

// Lidarr trackedDownloadState values that mean the download finished but
// Lidarr did not import it. Only these are offered to Cuearr by the poller.
const (
	LidarrStateImportPending = "importPending"
	LidarrStateImportBlocked = "importBlocked"
	LidarrStateImportFailed  = "importFailed"
)

// DefaultLidarrQueuePollMinSec is the shortest allowed queue poll interval.
const DefaultLidarrQueuePollMinSec = 30

// LidarrQueueStuck reports whether a queue item is finished but not importable.
func LidarrQueueStuck(trackedDownloadState string) bool {
	switch strings.TrimSpace(trackedDownloadState) {
	case LidarrStateImportPending, LidarrStateImportBlocked, LidarrStateImportFailed:
		return true
	}
	return false
}

// LidarrQueuePollInterval returns the effective queue poll period in seconds.
// Zero or less disables the poller; positive values below the floor are raised.
func (s Settings) LidarrQueuePollInterval() int {
	if s.LidarrQueuePollIntervalSec <= 0 {
		return 0
	}
	if s.LidarrQueuePollIntervalSec < DefaultLidarrQueuePollMinSec {
		return DefaultLidarrQueuePollMinSec
	}
	if s.LidarrQueuePollIntervalSec > 24*60*60 {
		return 24 * 60 * 60
	}
	return s.LidarrQueuePollIntervalSec
}

// UnmapLidarrPath is the inverse of MapLidarrPath: it turns a path Lidarr
// reports (rule.To) back into the path Cuearr sees (rule.From). The bool is
// false when no rule matched.
func UnmapLidarrPath(path string, rules []PathMapRule) (string, bool) {
	for _, rule := range rules {
		if rule.To == "" || rule.From == "" {
			continue
		}
		to := strings.TrimRight(rule.To, `/\`)
		if to == "" || !strings.HasPrefix(path, to) {
			continue
		}
		rest := path[len(to):]
		if rest == "" {
			return rule.From, true
		}
		if rest[0] == '/' || rest[0] == '\\' {
			return strings.TrimRight(rule.From, `/\`) + rest, true
		}
	}
	return path, false
}
