package evidence

import (
	"testing"
	"time"
)

func TestPendingScanRetryDelayUsesBoundedExponentialBackoff(t *testing.T) {
	worker := &PendingScanWorker{RetryBaseDelay: 10 * time.Second, MaxRetryDelay: 45 * time.Second}
	cases := []struct {
		attempt int32
		want time.Duration
	}{
		{attempt: 1, want: 10 * time.Second},
		{attempt: 2, want: 10 * time.Second},
		{attempt: 3, want: 20 * time.Second},
		{attempt: 4, want: 40 * time.Second},
		{attempt: 5, want: 45 * time.Second},
		{attempt: 12, want: 45 * time.Second},
	}
	for _, test := range cases {
		if got := worker.retryDelay(test.attempt); got != test.want {
			t.Errorf("retryDelay(%d) = %s, want %s", test.attempt, got, test.want)
		}
	}
}

func TestPendingScanRetryDelayDefaultsAreBounded(t *testing.T) {
	worker := &PendingScanWorker{}
	if got := worker.retryDelay(1); got != 30*time.Second {
		t.Fatalf("first default retry delay = %s, want 30s", got)
	}
	if got := worker.retryDelay(20); got != time.Hour {
		t.Fatalf("maximum default retry delay = %s, want 1h", got)
	}
}
