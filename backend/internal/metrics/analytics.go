package metrics

import "github.com/prometheus/client_golang/prometheus"

// Product analytics pipeline health (the events themselves are counted by AnalyticsEvents).
var (
	AnalyticsEventsDropped = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "analytics_events_dropped_total",
		Help: "Analytics events dropped by reason (buffer_full|closed|not_allowed|insert_error).",
	}, []string{"reason"})
	AnalyticsFlushDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: ns, Name: "analytics_flush_duration_seconds", Help: "Time to insert one batch of analytics events.",
		Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5},
	})
	AnalyticsBufferLength = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: ns, Name: "analytics_buffer_length", Help: "Analytics events waiting in the in-memory buffer.",
	})
	AnalyticsRefreshDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: ns, Name: "analytics_refresh_duration_seconds", Help: "Duration of a full analytics materialized view refresh.",
		Buckets: []float64{.05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120, 300},
	})
	AnalyticsRefreshes = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "analytics_refreshes_total", Help: "Analytics refresh runs by outcome (ok|error|skipped).",
	}, []string{"status"})
)

func init() {
	Registry.MustRegister(AnalyticsEventsDropped, AnalyticsFlushDuration, AnalyticsBufferLength,
		AnalyticsRefreshDuration, AnalyticsRefreshes)
}
