package jobs

import (
	"blockexchange/api"
	"blockexchange/core"
	"blockexchange/db"
	"blockexchange/metrics"
	"blockexchange/notify"
	"blockexchange/types"
	"fmt"
	"time"

	"cirello.io/pglock"
	"github.com/sirupsen/logrus"
)

func Start(repos *db.Repositories, api *api.Api) {
	cfg := types.CreateConfig()
	c := core.New(cfg, repos)

	if cfg.ExecuteJobs {
		// start jobs
		go cleanupSchemas(repos.SchemaRepo, repos.PGLock)
		go updateScreenshots(c, api.SchemaSearchRepo, repos.PGLock)
		go syncLuantiMedia(c, repos.PGLock)
		go syncGitMedia(c, repos.PGLock)
		go ircDigest(api.SchemaSearchRepo, repos.PGLock)
	}
	// per-node stats job
	go updateStats(api, repos.PGLock)

}

// runLocked executes fn every interval while holding the named cluster-wide lock
func runLocked(pgl *pglock.Client, name string, interval time.Duration, fn func() error) {
	for {
		lock, err := pgl.Acquire(name)
		if err != nil {
			logrus.WithError(err).WithField("job", name).Error("job lock")
			metrics.JobLockErrors.WithLabelValues(name).Inc()
			time.Sleep(time.Second * 10)
			continue
		}

		runJob(name, fn)

		lock.Close()
		time.Sleep(interval)
	}
}

// executes a single job run, logs the error and records the metrics
func runJob(name string, fn func() error) {
	start := time.Now()
	err := fn()
	metrics.JobDuration.WithLabelValues(name).Observe(time.Since(start).Seconds())

	if err != nil {
		logrus.WithError(err).WithField("job", name).Error("job failed")
		metrics.JobRuns.WithLabelValues(name, "error").Inc()
		return
	}
	metrics.JobRuns.WithLabelValues(name, "ok").Inc()
	metrics.JobLastSuccess.WithLabelValues(name).SetToCurrentTime()
}

func updateStats(api *api.Api, pgl *pglock.Client) {
	runLocked(pgl, "update-stats", 30*time.Minute, api.UpdateStats)
}

func cleanupSchemas(schemarepo *db.SchemaRepository, pgl *pglock.Client) {
	runLocked(pgl, "schema-cleanup", 5*time.Minute, func() error {
		logrus.Trace("Removing old and incomplete schemas")
		now := time.Now().UnixMilli()
		return schemarepo.DeleteOldIncompleteSchema(now - (3600 * 1000 * 24))
	})
}

func updateScreenshots(c *core.Core, sr *db.SchemaSearchRepository, pgl *pglock.Client) {
	from := time.Now().Add(-10 * time.Minute).UnixMilli()

	runLocked(pgl, "update-screenshots", 5*time.Minute, func() error {
		logrus.Trace("updating schema previews")
		complete := true
		list, err := sr.Search(&types.SchemaSearchRequest{
			FromMtime: &from,
			Complete:  &complete,
		})
		if err != nil {
			return fmt.Errorf("schema search: %w", err)
		}

		for _, r := range list {
			logrus.WithFields(logrus.Fields{
				"uid":   r.Schema.UID,
				"mtime": r.Schema.Mtime,
			}).Debug("Updating schema screenshot")
			_, err = c.UpdatePreview(r.Schema)
			if err != nil {
				logrus.Errorf("schema preview update error: '%s', %v", r.Schema.UID, err)
				continue
			}

			// shift mtime window to max mtime from result
			if r.Schema.Mtime > from {
				from = r.Schema.Mtime
			}
		}
		return nil
	})
}

// fetches node definitions and media files from the configured luanti servers once a day,
// checked hourly so the schedule survives restarts
func syncLuantiMedia(c *core.Core, pgl *pglock.Client) {
	runLocked(pgl, "luanti-media-sync", time.Hour, func() error {
		// errors are handled per connection
		c.SyncDueLuantiMediaConnections(24 * time.Hour)
		return nil
	})
}

// imports the media files of the git sources once a day, checked hourly so the schedule survives restarts
func syncGitMedia(c *core.Core, pgl *pglock.Client) {
	runLocked(pgl, "git-media-sync", time.Hour, func() error {
		// errors are handled per source
		c.SyncDueGitMediaSources(24 * time.Hour)
		return nil
	})
}

// digestSlot returns the most recent digest time (hour:00 utc) at or before now
func digestSlot(now time.Time, hour int) time.Time {
	now = now.UTC()
	slot := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	if slot.After(now) {
		slot = slot.AddDate(0, 0, -1)
	}
	return slot
}

// posts a daily irc digest of the schematics updated in the last 24h
func ircDigest(sr *db.SchemaSearchRepository, pgl *pglock.Client) {
	hour := notify.IRCDigestHour()
	// only future slots fire, a restart after the digest time doesn't resend it (in-memory state)
	lastSlot := digestSlot(time.Now(), hour)

	runLocked(pgl, "irc-digest", 5*time.Minute, func() error {
		now := time.Now()
		slot := digestSlot(now, hour)
		if !slot.After(lastSlot) || !notify.IRCConnected() {
			// not due yet, or not connected (retried on the next run)
			return nil
		}

		complete := true
		from := now.Add(-24 * time.Hour).UnixMilli()
		limit := 5
		order_column := "mtime"
		order_direction := "desc"
		search := &types.SchemaSearchRequest{
			Complete:       &complete,
			FromMtime:      &from,
			OrderColumn:    &order_column,
			OrderDirection: &order_direction,
		}

		total, err := sr.Count(search)
		if err != nil {
			return fmt.Errorf("schema count: %w", err)
		}
		search.Limit = &limit
		list, err := sr.Search(search)
		if err != nil {
			return fmt.Errorf("schema search: %w", err)
		}

		if len(list) > 0 {
			notify.SchemaDigest(list, total)
		}
		lastSlot = slot
		return nil
	})
}
