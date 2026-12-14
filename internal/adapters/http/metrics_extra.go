package httpapi

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marcatos/cuearr/internal/ports"
)

func renderQueuePollMetrics(status ports.QueuePollStatus) string {
	var b strings.Builder
	enabled := 0
	if status.Enabled {
		enabled = 1
	}
	b.WriteString("# HELP cuearr_lidarr_queue_poller_enabled 1 when the Lidarr queue poller is on.\n")
	b.WriteString("# TYPE cuearr_lidarr_queue_poller_enabled gauge\n")
	fmt.Fprintf(&b, "cuearr_lidarr_queue_poller_enabled %d\n", enabled)
	b.WriteString("# HELP cuearr_lidarr_queue_polls_total Lidarr queue polls since start.\n")
	b.WriteString("# TYPE cuearr_lidarr_queue_polls_total counter\n")
	fmt.Fprintf(&b, "cuearr_lidarr_queue_polls_total %d\n", status.Polls)
	b.WriteString("# HELP cuearr_lidarr_queue_poll_errors_total Lidarr queue polls that failed since start.\n")
	b.WriteString("# TYPE cuearr_lidarr_queue_poll_errors_total counter\n")
	fmt.Fprintf(&b, "cuearr_lidarr_queue_poll_errors_total %d\n", status.Errors)
	b.WriteString("# HELP cuearr_lidarr_queue_enqueued_total Jobs enqueued from the Lidarr queue since start.\n")
	b.WriteString("# TYPE cuearr_lidarr_queue_enqueued_total counter\n")
	fmt.Fprintf(&b, "cuearr_lidarr_queue_enqueued_total %d\n", status.Enqueued)
	b.WriteString("# HELP cuearr_lidarr_queue_skipped_total Lidarr queue items skipped since start, by reason.\n")
	b.WriteString("# TYPE cuearr_lidarr_queue_skipped_total counter\n")
	skipped := make(map[string]int, len(status.Skipped))
	for key, value := range status.Skipped {
		skipped[key] = int(value)
	}
	writeGauge(&b, "cuearr_lidarr_queue_skipped_total", "reason", skipped)
	return b.String()
}

func renderMediaRefreshMetrics(counts map[string]map[string]int64) string {
	if len(counts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("# HELP cuearr_media_refresh_total Media server refresh requests since start, by server and result.\n")
	b.WriteString("# TYPE cuearr_media_refresh_total counter\n")
	servers := make([]string, 0, len(counts))
	for server := range counts {
		servers = append(servers, server)
	}
	sort.Strings(servers)
	for _, server := range servers {
		results := make([]string, 0, len(counts[server]))
		for result := range counts[server] {
			results = append(results, result)
		}
		sort.Strings(results)
		for _, result := range results {
			fmt.Fprintf(&b, "cuearr_media_refresh_total{server=%q,result=%q} %d\n", server, result, counts[server][result])
		}
	}
	return b.String()
}

func renderPCMMismatchMetrics(count int64) string {
	return "# HELP cuearr_verify_pcm_mismatches_total Split jobs rejected since start because track PCM was not bit-exact with the image.\n" +
		"# TYPE cuearr_verify_pcm_mismatches_total counter\n" +
		fmt.Sprintf("cuearr_verify_pcm_mismatches_total %d\n", count)
}

func renderWebhookDeliveryMetrics(counts map[string]map[string]int64) string {
	var b strings.Builder
	b.WriteString("# HELP cuearr_webhook_deliveries_total Webhook notices since start, by event and result (ok, retried_ok, failed).\n")
	b.WriteString("# TYPE cuearr_webhook_deliveries_total counter\n")
	events := make([]string, 0, len(counts))
	for event := range counts {
		events = append(events, event)
	}
	sort.Strings(events)
	for _, event := range events {
		results := make([]string, 0, len(counts[event]))
		for result := range counts[event] {
			results = append(results, result)
		}
		sort.Strings(results)
		for _, result := range results {
			fmt.Fprintf(&b, "cuearr_webhook_deliveries_total{event=%q,result=%q} %d\n", event, result, counts[event][result])
		}
	}
	return b.String()
}
