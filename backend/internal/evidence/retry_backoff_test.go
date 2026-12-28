package evidence

import (
	"testing"
	"time"
)

func TestRetryBackoffIsExponentialAndCapped(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{attempt: 0, want: time.Minute},
		{attempt: 1, want: 2 * time.Minute},
		{attempt: 2, want: 4 * time.Minute},
		{attempt: 5, want: 32 * time.Minute},
		{attempt: 6, want: time.Hour},
		{attempt: 1000, want: time.Hour},
	}
	for _, tc := range cases {
		if got := retryBackoff(tc.attempt); got != tc.want {
			t.Errorf("retryBackoff(%d) = %s, want %s", tc.attempt, got, tc.want)
		}
	}
}
