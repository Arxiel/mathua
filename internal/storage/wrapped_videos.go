package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	WrappedVideoStatusQueued    = "queued"
	WrappedVideoStatusRendering = "rendering"
	WrappedVideoStatusReady     = "ready"
	WrappedVideoStatusFailed    = "failed"
)

// WrappedVideo is one rendered film artifact for a learner and campaign year.
// The artifact bytes live in blob storage; this row records the render state
// and object identifiers.
type WrappedVideo struct {
	Year               int       `json:"year"`
	StudentID          string    `json:"student_id,omitempty"`
	FilmVersion        int       `json:"film_version"`
	CalculationVersion int       `json:"calculation_version"`
	Status             string    `json:"status"`
	FilmObjectID       string    `json:"film_object_id,omitempty"`
	PosterObjectID     string    `json:"poster_object_id,omitempty"`
	DurationMS         int64     `json:"duration_ms"`
	Width              int       `json:"width"`
	Height             int       `json:"height"`
	Bytes              int64     `json:"bytes"`
	Checksum           string    `json:"checksum,omitempty"`
	Error              string    `json:"error,omitempty"`
	Attempts           int       `json:"attempts"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	RenderedAt         time.Time `json:"rendered_at,omitempty"`
}

// WrappedVideoCoverage summarizes artifact counts for an admin campaign view.
type WrappedVideoCoverage struct {
	Year        int `json:"year"`
	FilmVersion int `json:"film_version"`
	Total       int `json:"total"`
	Queued      int `json:"queued"`
	Rendering   int `json:"rendering"`
	Ready       int `json:"ready"`
	Failed      int `json:"failed"`
}

func validWrappedVideoStatus(status string) bool {
	switch status {
	case WrappedVideoStatusQueued, WrappedVideoStatusRendering,
		WrappedVideoStatusReady, WrappedVideoStatusFailed:
		return true
	default:
		return false
	}
}

func scanWrappedVideo(scanner interface{ Scan(...any) error }) (*WrappedVideo, error) {
	var v WrappedVideo
	var createdAt, updatedAt, renderedAt int64
	if err := scanner.Scan(
		&v.Year, &v.StudentID, &v.FilmVersion, &v.CalculationVersion, &v.Status,
		&v.FilmObjectID, &v.PosterObjectID, &v.DurationMS, &v.Width, &v.Height,
		&v.Bytes, &v.Checksum, &v.Error, &v.Attempts,
		&createdAt, &updatedAt, &renderedAt,
	); err != nil {
		return nil, err
	}
	v.CreatedAt = unixNanoToTime(createdAt)
	v.UpdatedAt = unixNanoToTime(updatedAt)
	v.RenderedAt = unixNanoToTime(renderedAt)
	return &v, nil
}

// GetWrappedVideo returns the current artifact row for a learner film.
func (a wrappedAccess) GetWrappedVideo(year int, studentID string, filmVersion int) (*WrappedVideo, error) {
	row := a.readDB.QueryRow(a.rebind(`
		SELECT year, student_id, film_version, calculation_version, status,
		       film_object_id, poster_object_id, duration_ms, width, height,
		       bytes, checksum, last_error, attempts, created_at, updated_at, rendered_at
		FROM wrapped_videos
		WHERE year = ? AND student_id = ? AND film_version = ?`),
		year, strings.TrimSpace(studentID), filmVersion)
	v, err := scanWrappedVideo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get wrapped video: %w", err)
	}
	return v, nil
}

// UpsertWrappedVideo creates or replaces the artifact state for a learner film.
func (a wrappedAccess) UpsertWrappedVideo(v WrappedVideo) error {
	v.StudentID = strings.TrimSpace(v.StudentID)
	if v.Year < 1 {
		return errors.New("upsert wrapped video: year is required")
	}
	if v.StudentID == "" {
		return errors.New("upsert wrapped video: student is required")
	}
	if v.FilmVersion < 1 {
		return errors.New("upsert wrapped video: film version must be positive")
	}
	if v.Status == "" {
		v.Status = WrappedVideoStatusQueued
	}
	if !validWrappedVideoStatus(v.Status) {
		return fmt.Errorf("upsert wrapped video: invalid status %q", v.Status)
	}
	now := time.Now().UTC()
	if v.CreatedAt.IsZero() {
		v.CreatedAt = now
	}
	if v.UpdatedAt.IsZero() {
		v.UpdatedAt = now
	}
	v.Error = strings.TrimSpace(v.Error)
	_, err := a.db.Exec(a.rebind(`
		INSERT INTO wrapped_videos (
			year, student_id, film_version, calculation_version, status,
			film_object_id, poster_object_id, duration_ms, width, height,
			bytes, checksum, last_error, attempts, created_at, updated_at, rendered_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (year, student_id, film_version) DO UPDATE SET
			calculation_version = excluded.calculation_version,
			status = excluded.status,
			film_object_id = excluded.film_object_id,
			poster_object_id = excluded.poster_object_id,
			duration_ms = excluded.duration_ms,
			width = excluded.width,
			height = excluded.height,
			bytes = excluded.bytes,
			checksum = excluded.checksum,
			last_error = excluded.last_error,
			attempts = excluded.attempts,
			updated_at = excluded.updated_at,
			rendered_at = excluded.rendered_at`),
		v.Year, v.StudentID, v.FilmVersion, v.CalculationVersion, v.Status,
		v.FilmObjectID, v.PosterObjectID, v.DurationMS, v.Width, v.Height,
		v.Bytes, v.Checksum, v.Error, v.Attempts,
		timeToUnixNano(v.CreatedAt), timeToUnixNano(v.UpdatedAt), timeToUnixNano(v.RenderedAt),
	)
	if err != nil {
		return fmt.Errorf("upsert wrapped video: %w", err)
	}
	return nil
}

// ListWrappedVideos returns artfacts for one campaign year ordered so failed
// and active rows surface first for admin coverage views.
func (a wrappedAccess) ListWrappedVideos(year, limit int) ([]WrappedVideo, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := a.readDB.Query(a.rebind(`
		SELECT year, student_id, film_version, calculation_version, status,
		       film_object_id, poster_object_id, duration_ms, width, height,
		       bytes, checksum, last_error, attempts, created_at, updated_at, rendered_at
		FROM wrapped_videos
		WHERE year = ?
		ORDER BY CASE status WHEN 'failed' THEN 0 WHEN 'rendering' THEN 1 WHEN 'queued' THEN 2 ELSE 3 END,
		         updated_at DESC, student_id ASC
		LIMIT ?`), year, limit)
	if err != nil {
		return nil, fmt.Errorf("list wrapped videos: %w", err)
	}
	defer rows.Close()
	out := make([]WrappedVideo, 0)
	for rows.Next() {
		v, err := scanWrappedVideo(rows)
		if err != nil {
			return nil, fmt.Errorf("scan wrapped video: %w", err)
		}
		out = append(out, *v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wrapped videos: %w", err)
	}
	return out, nil
}

// ListWrappedVideosForStudent returns every artifact row owned by a learner
// across years and film versions. Used to remove stored blobs on account delete.
func (a wrappedAccess) ListWrappedVideosForStudent(studentID string) ([]WrappedVideo, error) {
	studentID = strings.TrimSpace(studentID)
	if studentID == "" {
		return nil, nil
	}
	rows, err := a.readDB.Query(a.rebind(`
		SELECT year, student_id, film_version, calculation_version, status,
		       film_object_id, poster_object_id, duration_ms, width, height,
		       bytes, checksum, last_error, attempts, created_at, updated_at, rendered_at
		FROM wrapped_videos
		WHERE student_id = ?
		ORDER BY year DESC, film_version DESC`), studentID)
	if err != nil {
		return nil, fmt.Errorf("list wrapped videos for student: %w", err)
	}
	defer rows.Close()
	out := make([]WrappedVideo, 0)
	for rows.Next() {
		v, err := scanWrappedVideo(rows)
		if err != nil {
			return nil, fmt.Errorf("scan wrapped video for student: %w", err)
		}
		if v != nil {
			out = append(out, *v)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wrapped videos for student: %w", err)
	}
	return out, nil
}

// WrappedVideoCoverage counts artifact states for one year and film version.
func (a wrappedAccess) WrappedVideoCoverage(year, filmVersion int) (*WrappedVideoCoverage, error) {
	cov := &WrappedVideoCoverage{Year: year, FilmVersion: filmVersion}
	err := a.readDB.QueryRow(a.rebind(`
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN status = 'queued' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN status = 'rendering' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN status = 'ready' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0)
		FROM wrapped_videos
		WHERE year = ? AND film_version = ?`), year, filmVersion).
		Scan(&cov.Total, &cov.Queued, &cov.Rendering, &cov.Ready, &cov.Failed)
	if err != nil {
		return nil, fmt.Errorf("wrapped video coverage: %w", err)
	}
	return cov, nil
}

// WrappedPublicVideo is one privacy-scoped film rendered for a learner's
// public Wrapped share link. Its object bytes live in blob storage; the row
// records the share fingerprint the render was built from so section or
// privacy changes invalidate stale artifacts without leaking hidden data.
type WrappedPublicVideo struct {
	Year               int       `json:"year"`
	StudentID          string    `json:"student_id,omitempty"`
	FilmVersion        int       `json:"film_version"`
	CalculationVersion int       `json:"calculation_version"`
	ShareFingerprint   string    `json:"share_fingerprint"`
	Status             string    `json:"status"`
	FilmObjectID       string    `json:"film_object_id,omitempty"`
	PosterObjectID     string    `json:"poster_object_id,omitempty"`
	DurationMS         int64     `json:"duration_ms"`
	Width              int       `json:"width"`
	Height             int       `json:"height"`
	Bytes              int64     `json:"bytes"`
	Checksum           string    `json:"checksum,omitempty"`
	Error              string    `json:"error,omitempty"`
	Attempts           int       `json:"attempts"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	RenderedAt         time.Time `json:"rendered_at,omitempty"`
}

func scanWrappedPublicVideo(scanner interface{ Scan(...any) error }) (*WrappedPublicVideo, error) {
	var v WrappedPublicVideo
	var createdAt, updatedAt, renderedAt int64
	if err := scanner.Scan(
		&v.Year, &v.StudentID, &v.FilmVersion, &v.CalculationVersion, &v.ShareFingerprint, &v.Status,
		&v.FilmObjectID, &v.PosterObjectID, &v.DurationMS, &v.Width, &v.Height,
		&v.Bytes, &v.Checksum, &v.Error, &v.Attempts,
		&createdAt, &updatedAt, &renderedAt,
	); err != nil {
		return nil, err
	}
	v.CreatedAt = unixNanoToTime(createdAt)
	v.UpdatedAt = unixNanoToTime(updatedAt)
	v.RenderedAt = unixNanoToTime(renderedAt)
	return &v, nil
}

// GetWrappedPublicVideo returns the current public-share artifact row.
func (a wrappedAccess) GetWrappedPublicVideo(year int, studentID string, filmVersion int) (*WrappedPublicVideo, error) {
	row := a.readDB.QueryRow(a.rebind(`
		SELECT year, student_id, film_version, calculation_version, share_fingerprint, status,
		       film_object_id, poster_object_id, duration_ms, width, height,
		       bytes, checksum, last_error, attempts, created_at, updated_at, rendered_at
		FROM wrapped_public_videos
		WHERE year = ? AND student_id = ? AND film_version = ?`),
		year, strings.TrimSpace(studentID), filmVersion)
	v, err := scanWrappedPublicVideo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get wrapped public video: %w", err)
	}
	return v, nil
}

// UpsertWrappedPublicVideo creates or replaces the public-share artifact state.
func (a wrappedAccess) UpsertWrappedPublicVideo(v WrappedPublicVideo) error {
	v.StudentID = strings.TrimSpace(v.StudentID)
	if v.Year < 1 {
		return errors.New("upsert wrapped public video: year is required")
	}
	if v.StudentID == "" {
		return errors.New("upsert wrapped public video: student is required")
	}
	if v.FilmVersion < 1 {
		return errors.New("upsert wrapped public video: film version must be positive")
	}
	if v.Status == "" {
		v.Status = WrappedVideoStatusQueued
	}
	if !validWrappedVideoStatus(v.Status) {
		return fmt.Errorf("upsert wrapped public video: invalid status %q", v.Status)
	}
	now := time.Now().UTC()
	if v.CreatedAt.IsZero() {
		v.CreatedAt = now
	}
	if v.UpdatedAt.IsZero() {
		v.UpdatedAt = now
	}
	v.ShareFingerprint = strings.TrimSpace(v.ShareFingerprint)
	v.Error = strings.TrimSpace(v.Error)
	_, err := a.db.Exec(a.rebind(`
		INSERT INTO wrapped_public_videos (
			year, student_id, film_version, calculation_version, share_fingerprint, status,
			film_object_id, poster_object_id, duration_ms, width, height,
			bytes, checksum, last_error, attempts, created_at, updated_at, rendered_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (year, student_id, film_version) DO UPDATE SET
			calculation_version = excluded.calculation_version,
			share_fingerprint = excluded.share_fingerprint,
			status = excluded.status,
			film_object_id = excluded.film_object_id,
			poster_object_id = excluded.poster_object_id,
			duration_ms = excluded.duration_ms,
			width = excluded.width,
			height = excluded.height,
			bytes = excluded.bytes,
			checksum = excluded.checksum,
			last_error = excluded.last_error,
			attempts = excluded.attempts,
			updated_at = excluded.updated_at,
			rendered_at = excluded.rendered_at`),
		v.Year, v.StudentID, v.FilmVersion, v.CalculationVersion, v.ShareFingerprint, v.Status,
		v.FilmObjectID, v.PosterObjectID, v.DurationMS, v.Width, v.Height,
		v.Bytes, v.Checksum, v.Error, v.Attempts,
		timeToUnixNano(v.CreatedAt), timeToUnixNano(v.UpdatedAt), timeToUnixNano(v.RenderedAt),
	)
	if err != nil {
		return fmt.Errorf("upsert wrapped public video: %w", err)
	}
	return nil
}

// ListWrappedPublicVideosForStudent returns every public-share artifact row
// owned by a learner so account deletion can remove the stored objects.
func (a wrappedAccess) ListWrappedPublicVideosForStudent(studentID string) ([]WrappedPublicVideo, error) {
	studentID = strings.TrimSpace(studentID)
	if studentID == "" {
		return nil, nil
	}
	rows, err := a.readDB.Query(a.rebind(`
		SELECT year, student_id, film_version, calculation_version, share_fingerprint, status,
		       film_object_id, poster_object_id, duration_ms, width, height,
		       bytes, checksum, last_error, attempts, created_at, updated_at, rendered_at
		FROM wrapped_public_videos
		WHERE student_id = ?
		ORDER BY year DESC, film_version DESC`), studentID)
	if err != nil {
		return nil, fmt.Errorf("list wrapped public videos for student: %w", err)
	}
	defer rows.Close()
	out := make([]WrappedPublicVideo, 0)
	for rows.Next() {
		v, err := scanWrappedPublicVideo(rows)
		if err != nil {
			return nil, fmt.Errorf("scan wrapped public video for student: %w", err)
		}
		if v != nil {
			out = append(out, *v)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wrapped public videos for student: %w", err)
	}
	return out, nil
}

// WrappedFilmRenderJobKind is the durable background_jobs kind used for both
// personal and public Wrapped film renders.
const WrappedFilmRenderJobKind = "wrapped.film.render"

// WrappedFilmQueueStats is a read-only health projection of wrapped film jobs
// in the durable background queue. It is used by admin monitoring, Prometheus
// metrics and the worker stale-queue alert task.
type WrappedFilmQueueStats struct {
	Queued              int64     `json:"queued"`
	Running             int64     `json:"running"`
	Succeeded           int64     `json:"succeeded"`
	Dead                int64     `json:"dead"`
	OldestQueuedAt      time.Time `json:"oldest_queued_at,omitempty"`
	OldestQueuedSeconds int64     `json:"oldest_queued_seconds"`
	LastDeadAt          time.Time `json:"last_dead_at,omitempty"`
	LastDeadError       string    `json:"last_dead_error,omitempty"`
}

// WrappedFilmQueueStats returns queue counts and staleness information for
// wrapped.film.render jobs.
func (a wrappedAccess) WrappedFilmQueueStats() (*WrappedFilmQueueStats, error) {
	out := &WrappedFilmQueueStats{}
	var oldestQueued, lastDead sql.NullInt64
	var lastDeadError sql.NullString
	err := a.readDB.QueryRow(a.rebind(`
		SELECT
			COALESCE(SUM(CASE WHEN status = 'queued' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'running' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'succeeded' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'dead' THEN 1 ELSE 0 END), 0),
			MIN(CASE WHEN status = 'queued' THEN created_at END),
			MAX(CASE WHEN status = 'dead' THEN updated_at END),
			(SELECT last_error FROM background_jobs WHERE kind = ? AND status = 'dead' ORDER BY updated_at DESC LIMIT 1)
		FROM background_jobs
		WHERE kind = ?`), WrappedFilmRenderJobKind, WrappedFilmRenderJobKind).
		Scan(&out.Queued, &out.Running, &out.Succeeded, &out.Dead, &oldestQueued, &lastDead, &lastDeadError)
	if err != nil {
		return nil, fmt.Errorf("wrapped film queue stats: %w", err)
	}
	now := time.Now().UTC()
	if oldestQueued.Valid && oldestQueued.Int64 > 0 {
		out.OldestQueuedAt = unixNanoToTime(oldestQueued.Int64)
		if age := now.Sub(out.OldestQueuedAt); age > 0 {
			out.OldestQueuedSeconds = int64(age.Seconds())
		}
	}
	if lastDead.Valid && lastDead.Int64 > 0 {
		out.LastDeadAt = unixNanoToTime(lastDead.Int64)
	}
	if lastDeadError.Valid {
		out.LastDeadError = lastDeadError.String
	}
	return out, nil
}
