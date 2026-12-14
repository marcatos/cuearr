package lidarr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/marcatos/cuearr/internal/ports"
)

const (
	queuePageSize  = 100
	queueMaxPages  = 50
	queueBodyLimit = 8 << 20
)

type queuePage struct {
	Page         int           `json:"page"`
	PageSize     int           `json:"pageSize"`
	TotalRecords int           `json:"totalRecords"`
	Records      []queueRecord `json:"records"`
}

type queueRecord struct {
	ID                    int    `json:"id"`
	DownloadID            string `json:"downloadId"`
	Title                 string `json:"title"`
	Status                string `json:"status"`
	TrackedDownloadStatus string `json:"trackedDownloadStatus"`
	TrackedDownloadState  string `json:"trackedDownloadState"`
	OutputPath            string `json:"outputPath"`
}

// Queue reads every page of GET /api/v1/queue, including items Lidarr could
// not match to an artist (those are the usual CUE+image blocks).
func (c Client) Queue(ctx context.Context) ([]ports.LidarrQueueItem, error) {
	var out []ports.LidarrQueueItem
	for page := 1; page <= queueMaxPages; page++ {
		query := url.Values{}
		query.Set("page", strconv.Itoa(page))
		query.Set("pageSize", strconv.Itoa(queuePageSize))
		query.Set("includeUnknownArtistItems", "true")
		body, err := c.doLimited(ctx, http.MethodGet, "/api/v1/queue?"+query.Encode(), nil, "lidarr_queue", queueBodyLimit)
		if err != nil {
			return nil, err
		}
		var decoded queuePage
		if err := json.Unmarshal(body, &decoded); err != nil {
			return nil, fmt.Errorf("decode Lidarr queue page %d: %w", page, err)
		}
		for _, record := range decoded.Records {
			out = append(out, ports.LidarrQueueItem{
				ID:                    record.ID,
				DownloadID:            record.DownloadID,
				Title:                 record.Title,
				Status:                record.Status,
				TrackedDownloadStatus: record.TrackedDownloadStatus,
				TrackedDownloadState:  record.TrackedDownloadState,
				OutputPath:            record.OutputPath,
			})
		}
		if len(decoded.Records) == 0 || len(out) >= decoded.TotalRecords {
			return out, nil
		}
	}
	return out, nil
}
