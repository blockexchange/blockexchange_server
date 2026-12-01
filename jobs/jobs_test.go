package jobs

import (
	"blockexchange/metrics"
	"errors"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestRunJobMetrics(t *testing.T) {
	ok := metrics.JobRuns.WithLabelValues("test-job", "ok")
	failed := metrics.JobRuns.WithLabelValues("test-job", "error")
	last := metrics.JobLastSuccess.WithLabelValues("test-job")

	runJob("test-job", func() error { return errors.New("broken") })
	assert.Equal(t, 1.0, testutil.ToFloat64(failed))
	assert.Equal(t, 0.0, testutil.ToFloat64(ok))
	assert.Equal(t, 0.0, testutil.ToFloat64(last))

	runJob("test-job", func() error { return nil })
	assert.Equal(t, 1.0, testutil.ToFloat64(ok))
	assert.Greater(t, testutil.ToFloat64(last), 0.0)
}

func TestDigestSlot(t *testing.T) {
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }

	assert.Equal(t, at(1, 18, 0), digestSlot(at(1, 18, 0), 18))
	assert.Equal(t, at(1, 18, 0), digestSlot(at(1, 23, 59), 18))
	assert.Equal(t, at(1, 18, 0), digestSlot(at(2, 17, 59), 18))
	assert.Equal(t, at(2, 18, 0), digestSlot(at(2, 18, 5), 18))
	assert.Equal(t, time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC), digestSlot(at(1, 0, 0), 18))
}
