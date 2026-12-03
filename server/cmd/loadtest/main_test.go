package main

import (
	"strings"
	"testing"
	"time"
)

func TestValidateOptions(t *testing.T) {
	valid := options{
		target:      defaultTarget,
		clients:     2,
		duration:    30 * time.Second,
		resultsPath: defaultResultsPath,
	}
	if err := validateOptions(valid); err != nil {
		t.Fatalf("valid options rejected: %v", err)
	}

	tests := []struct {
		name string
		edit func(*options)
		want string
	}{
		{
			name: "remote target",
			edit: func(opts *options) { opts.target = "ws://example.com:8080/connect" },
			want: "loopback",
		},
		{
			name: "non-websocket target",
			edit: func(opts *options) { opts.target = "http://127.0.0.1:8080/connect" },
			want: "ws://",
		},
		{
			name: "wrong endpoint",
			edit: func(opts *options) { opts.target = "ws://127.0.0.1:8080/" },
			want: "ending in /connect",
		},
		{
			name: "odd client count",
			edit: func(opts *options) { opts.clients = 3 },
			want: "even number",
		},
		{
			name: "too many clients",
			edit: func(opts *options) { opts.clients = 6 },
			want: "even number",
		},
		{
			name: "duration too long",
			edit: func(opts *options) { opts.duration = maxDuration + time.Second },
			want: "at most",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			opts := valid
			test.edit(&opts)
			err := validateOptions(opts)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("validateOptions() error = %v, want text %q", err, test.want)
			}
		})
	}
}

func TestSummarizeLatencies(t *testing.T) {
	got := summarizeLatencies([]float64{8, 1, 5, 2})
	if got.Count != 4 || got.Min != 1 || got.Max != 8 || got.Mean != 4 || got.P50 != 2 || got.P95 != 8 || got.P99 != 8 {
		t.Fatalf("summarizeLatencies() = %+v", got)
	}
	if empty := summarizeLatencies(nil); empty.Count != 0 {
		t.Fatalf("empty summary = %+v, want zero count", empty)
	}
}

func TestMetricsFinishKeepsEmptyFailuresAsArray(t *testing.T) {
	got := newMetrics(defaultTarget, 2, time.Second).finish(time.Now())
	if got.Failures == nil {
		t.Fatal("empty failures should be a non-nil slice for JSON output")
	}
}
