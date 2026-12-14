package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/marcatos/cuearr/internal/domain"
)

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	settings, err := s.deps.Settings.Get(r.Context())
	if err != nil || !settings.MetricsEnabled {
		http.NotFound(w, r)
		return
	}
	if s.deps.Jobs == nil {
		http.Error(w, "job store unavailable", http.StatusServiceUnavailable)
		return
	}
	jobs, err := s.deps.Jobs.List(r.Context(), 1000)
	if err != nil {
		http.Error(w, "metrics unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	out := renderMetrics(jobs)
	if s.deps.QueuePollStatus != nil {
		out += renderQueuePollMetrics(s.deps.QueuePollStatus())
	}
	if s.deps.MediaRefreshCounts != nil {
		out += renderMediaRefreshMetrics(s.deps.MediaRefreshCounts())
	}
	if s.deps.PCMMismatches != nil {
		out += renderPCMMismatchMetrics(s.deps.PCMMismatches())
	}
	if s.deps.WebhookDeliveries != nil {
		out += renderWebhookDeliveryMetrics(s.deps.WebhookDeliveries())
	}
	_, _ = w.Write([]byte(out))
}

func renderMetrics(jobs []domain.Job) string {
	byStatus := map[string]int{}
	byImport := map[string]int{}
	var durationSum float64
	var durationCount int
	for _, job := range jobs {
		status := job.Status
		if status == "" {
			status = "unknown"
		}
		byStatus[status]++
		importStatus := job.ImportStatus
		if importStatus == "" {
			importStatus = domain.ImportNone
		}
		byImport[importStatus]++
		if job.Status == domain.JobCompleted && !job.StartedAt.IsZero() && !job.FinishedAt.IsZero() {
			seconds := job.FinishedAt.Sub(job.StartedAt).Seconds()
			if seconds < 0 {
				seconds = 0
			}
			durationSum += seconds
			durationCount++
		}
	}
	var b strings.Builder
	b.WriteString("# HELP cuearr_jobs Jobs in the newest 1000 rows, by status.\n")
	b.WriteString("# TYPE cuearr_jobs gauge\n")
	writeGauge(&b, "cuearr_jobs", "status", byStatus)
	b.WriteString("# HELP cuearr_import_outcomes Import states in the newest 1000 rows.\n")
	b.WriteString("# TYPE cuearr_import_outcomes gauge\n")
	writeGauge(&b, "cuearr_import_outcomes", "status", byImport)
	b.WriteString("# HELP cuearr_split_duration_seconds_sum Sum of completed split durations in the newest 1000 rows.\n")
	b.WriteString("# TYPE cuearr_split_duration_seconds_sum gauge\n")
	fmt.Fprintf(&b, "cuearr_split_duration_seconds_sum %g\n", durationSum)
	b.WriteString("# HELP cuearr_split_duration_seconds_count Completed splits with a start and finish time.\n")
	b.WriteString("# TYPE cuearr_split_duration_seconds_count gauge\n")
	fmt.Fprintf(&b, "cuearr_split_duration_seconds_count %d\n", durationCount)
	return b.String()
}

func writeGauge(b *strings.Builder, name, label string, values map[string]int) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(b, "%s{%s=%q} %d\n", name, label, key, values[key])
	}
}
