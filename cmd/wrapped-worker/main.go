// Command wrapped-worker runs the standalone Wrapped film render worker.
//
// It consumes durable background_jobs rows of kind wrapped.film.render, renders
// each learner's film from their frozen Wrapped snapshot using the versioned
// film model, stores the MP4 and poster in the configured blob store and
// updates wrapped_videos.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chuma-beep/mathua/internal/blobs"
	"github.com/chuma-beep/mathua/internal/jobs"
	"github.com/chuma-beep/mathua/internal/leaderboard"
	"github.com/chuma-beep/mathua/internal/storage"
	"github.com/chuma-beep/mathua/internal/wrapped"
	"github.com/chuma-beep/mathua/internal/wrappedfilm"
)

func main() {
	once := flag.Bool("once", false, "process ready jobs once and exit")
	workerID := flag.String("worker-id", "", "stable worker identifier (default hostname-pid)")
	flag.Parse()
	log.SetFlags(log.LstdFlags | log.LUTC)

	if err := run(*once, *workerID); err != nil {
		log.Fatalf("wrapped-worker: %v", err)
	}
}

func run(once bool, workerID string) error {
	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()

	artifactStore, err := artifactStoreFromEnv()
	if err != nil {
		return err
	}
	renderer, err := rendererFromEnv()
	if err != nil {
		return err
	}
	handler := &wrappedfilm.Handler{
		Store:       store.Wrapped(),
		Renderer:    renderer,
		Artifacts:   artifactStore,
		FilmVersion: wrapped.FilmVersion,
		Now:         time.Now,
		Privacy: func(studentID string) (string, error) {
			raw, err := store.GetSettings(studentID)
			if err != nil {
				return "", err
			}
			return leaderboard.Privacy(raw), nil
		},
	}
	queue := store.Jobs()
	notifier := wrappedfilm.NewAlertNotifier(os.Getenv("MATHUA_ALERT_WEBHOOK_URL"))
	baseHandler := handler.Handle
	jobHandler := baseHandler
	if notifier != nil {
		jobHandler = func(ctx context.Context, job jobs.Job) error {
			err := baseHandler(ctx, job)
			if err != nil {
				terminal := job.Attempts >= job.MaxAttempts
				title := "Wrapped film render failed"
				if terminal {
					title = "Wrapped film render dead-lettered"
				}
				message := fmt.Sprintf("job=%s kind=%s attempts=%d/%d terminal=%t error=%s",
					job.ID, job.Kind, job.Attempts, job.MaxAttempts, terminal, jobs.CleanReason(err.Error()))
				alertCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				if aerr := notifier.Notify(alertCtx, title, message); aerr != nil {
					log.Printf("wrapped-worker: alert webhook: %v", aerr)
				}
				cancel()
			}
			return err
		}
	}
	var periodic []jobs.PeriodicTask
	if notifier != nil {
		staleAfter := envDurationSeconds("MATHUA_ALERT_QUEUED_STALE_SECONDS", 1800)
		if staleAfter > 0 {
			var lastAlertAt time.Time
			var lastAlertKey string
			periodic = append(periodic, jobs.PeriodicTask{
				Name:     "wrapped-film-queue-monitor",
				Interval: time.Minute,
				Run: func(ctx context.Context) error {
					stats, err := store.Wrapped().WrappedFilmQueueStats()
					if err != nil || stats == nil {
						return err
					}
					stale := stats.Queued > 0 && stats.OldestQueuedSeconds >= int64(staleAfter.Seconds())
					if !stale && stats.Dead == 0 {
						return nil
					}
					key := fmt.Sprintf("%d:%d", stats.Dead, stats.LastDeadAt.UnixNano())
					if stale {
						key += fmt.Sprintf(":q:%d", stats.OldestQueuedAt.UnixNano())
					}
					if key == lastAlertKey && time.Since(lastAlertAt) < 15*time.Minute {
						return nil
					}
					lastAlertKey = key
					lastAlertAt = time.Now()
					title := "Wrapped film queue needs attention"
					message := fmt.Sprintf("queued=%d running=%d dead=%d oldest_queued_seconds=%d last_error=%s",
						stats.Queued, stats.Running, stats.Dead, stats.OldestQueuedSeconds, stats.LastDeadError)
					if aerr := notifier.Notify(ctx, title, message); aerr != nil {
						return aerr
					}
					return nil
				},
			})
		}
	}
	if strings.TrimSpace(workerID) == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "worker"
		}
		workerID = fmt.Sprintf("%s-%d", host, os.Getpid())
	}
	worker, err := jobs.NewWorker(queue, jobs.WorkerOptions{
		WorkerID:     workerID,
		Handlers:     map[string]jobs.Handler{wrappedfilm.JobKind: jobHandler},
		Periodic:     periodic,
		Lease:        10 * time.Minute,
		PollInterval: 2 * time.Second,
		JobTimeout:   8 * time.Minute,
		Observer: func(kind string, dur time.Duration) {
			log.Printf("wrapped-worker: job kind=%s duration=%s", kind, dur.Round(time.Millisecond))
		},
	})
	if err != nil {
		return fmt.Errorf("new worker: %w", err)
	}
	if once {
		for {
			claimed, err := worker.RunOnce(context.Background())
			if err != nil {
				return err
			}
			if !claimed {
				return nil
			}
			log.Printf("wrapped-worker: processed one job")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("wrapped-worker %s: listening for %s jobs", workerID, wrappedfilm.JobKind)
	return worker.Run(ctx)
}

type workerStore interface {
	Wrapped() storage.WrappedStore
	Jobs() jobs.Store
	GetSettings(studentID string) (string, error)
	Close() error
}

func openStore() (workerStore, error) {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		store, err := storage.NewPostgresStore(dsn)
		if err != nil {
			return nil, fmt.Errorf("open postgres: %w", err)
		}
		return store, nil
	}
	path := strings.TrimSpace(os.Getenv("MATHUA_SQLITE_PATH"))
	if path == "" {
		path = strings.TrimPrefix(dsn, "sqlite:")
	}
	if path == "" {
		path = "mathua.db"
	}
	store, err := storage.NewSQLiteStore(path)
	if err != nil {
		return nil, err
	}
	return store, nil
}

func rendererFromEnv() (*wrappedfilm.CommandRenderer, error) {
	filmDir := strings.TrimSpace(os.Getenv("MATHUA_FILM_DIR"))
	envOr := func(key, fallback string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		if fallback != "" && filmDir != "" {
			return filepath.Join(filmDir, fallback)
		}
		return ""
	}
	renderer := &wrappedfilm.CommandRenderer{
		Python:        envOr("MATHUA_FILM_PYTHON", ""),
		Script:        envOr("MATHUA_FILM_SCRIPT", "scripts/build_wrapped_v2.py"),
		FontsDir:      envOr("MATHUA_FILM_FONTS", "fonts"),
		AudioPath:     envOr("MATHUA_FILM_AUDIO", "audio/wrapped.wav"),
		Bloodshot:     envOr("MATHUA_FILM_BLOODSHOT", ""),
		ProjectRender: strings.TrimSpace(os.Getenv("MATHUA_FILM_PROJECT_RENDER")),
		LDPath:        strings.TrimSpace(os.Getenv("MATHUA_FILM_LD_LIBRARY_PATH")),
		FFmpeg:        envOr("MATHUA_FILM_FFMPEG", ""),
		WorkRoot:      strings.TrimSpace(os.Getenv("MATHUA_FILM_WORK_ROOT")),
	}
	if renderer.Python == "" {
		renderer.Python = "/usr/bin/python3"
	}
	if renderer.Bloodshot == "" {
		renderer.Bloodshot = "bloodshot"
	}
	if renderer.FFmpeg == "" {
		renderer.FFmpeg = "ffmpeg"
	}
	return renderer, nil
}

func envDurationSeconds(key string, fallback int) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return time.Duration(fallback) * time.Second
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		log.Printf("wrapped-worker: ignoring invalid %s=%q; using %ds", key, raw, fallback)
		return time.Duration(fallback) * time.Second
	}
	return time.Duration(n) * time.Second
}

func artifactStoreFromEnv() (blobs.Store, error) {
	dir := strings.TrimSpace(os.Getenv("MATHUA_BLOB_DIR"))
	s3Endpoint := strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_ENDPOINT"))
	s3Bucket := strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_BUCKET"))
	s3Configured := s3Endpoint != "" || s3Bucket != "" ||
		strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_ACCESS_KEY")) != "" ||
		strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_SECRET_KEY")) != ""
	if dir != "" && s3Configured {
		return nil, errors.New("configure either MATHUA_BLOB_DIR or MATHUA_BLOB_S3_BUCKET, not both")
	}
	if dir == "" && !s3Configured {
		return nil, errors.New("wrapped-worker needs MATHUA_BLOB_DIR or MATHUA_BLOB_S3_BUCKET for film artifacts")
	}
	maxMB := 64
	if raw := strings.TrimSpace(os.Getenv("MATHUA_BLOB_MAX_MB")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 512 {
			return nil, fmt.Errorf("MATHUA_BLOB_MAX_MB must be between 1 and 512")
		}
		maxMB = n
	}
	limits := blobs.Limits{MaxSize: int64(maxMB) << 20}
	if dir != "" {
		store, err := blobs.NewLocalStore(dir, limits)
		if err != nil {
			return nil, fmt.Errorf("local artifact store: %w", err)
		}
		return store, nil
	}
	required := map[string]string{
		"MATHUA_BLOB_S3_ENDPOINT":   s3Endpoint,
		"MATHUA_BLOB_S3_BUCKET":     s3Bucket,
		"MATHUA_BLOB_S3_REGION":     strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_REGION")),
		"MATHUA_BLOB_S3_ACCESS_KEY": strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_ACCESS_KEY")),
		"MATHUA_BLOB_S3_SECRET_KEY": strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_SECRET_KEY")),
	}
	for key, value := range required {
		if value == "" {
			return nil, fmt.Errorf("%s is required for S3 artifact storage", key)
		}
	}
	pathStyle := false
	if raw := strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_PATH_STYLE")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("MATHUA_BLOB_S3_PATH_STYLE: %w", err)
		}
		pathStyle = parsed
	}
	store, err := blobs.NewS3Store(blobs.S3Config{
		Endpoint:  s3Endpoint,
		Region:    required["MATHUA_BLOB_S3_REGION"],
		Bucket:    s3Bucket,
		AccessKey: required["MATHUA_BLOB_S3_ACCESS_KEY"],
		SecretKey: required["MATHUA_BLOB_S3_SECRET_KEY"],
		Prefix:    strings.TrimSpace(os.Getenv("MATHUA_BLOB_S3_PREFIX")),
		PathStyle: pathStyle,
	}, limits)
	if err != nil {
		return nil, fmt.Errorf("S3 artifact store: %w", err)
	}
	return store, nil
}
