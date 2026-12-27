package wrappedfilm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chuma-beep/mathua/internal/blobs"
	"github.com/chuma-beep/mathua/internal/jobs"
	"github.com/chuma-beep/mathua/internal/storage"
	"github.com/chuma-beep/mathua/internal/wrapped"
)

const (
	// JobKind is the durable background_jobs kind handled by the render worker.
	JobKind = storage.WrappedFilmRenderJobKind

	// ArtifactKindFilm and ArtifactKindPoster are the two cached outputs.
	ArtifactKindFilm   = "film"
	ArtifactKindPoster = "poster"

	// JobScopePersonal renders the owner's full Wrapped film. JobScopePublic
	// renders the privacy-scoped film shown behind a public share token.
	JobScopePersonal = "personal"
	JobScopePublic   = "public"

	jobsMaxAttempts = 3
)

// JobPayload is the JSON body stored in background_jobs.payload.
type JobPayload struct {
	Year             int    `json:"year"`
	FilmVersion      int    `json:"film_version"`
	Scope            string `json:"scope,omitempty"`
	ShareFingerprint string `json:"share_fingerprint,omitempty"`
}

// Handler renders one wrapped film job and writes its artifact row + objects.
type Handler struct {
	Store       storage.WrappedStore
	Renderer    Renderer
	Artifacts   blobs.Store
	FilmVersion int
	Now         func() time.Time
	// Privacy returns the learner's current normalized leaderboard privacy
	// setting ("named", "anonymous" or "hidden"). Public renders call it before
	// building the scrubbed share projection and again before publishing a
	// finished artifact so privacy changes invalidate in-flight renders.
	Privacy func(studentID string) (string, error)
}

// EnqueueJob validates and enqueues a film render job. calcVersion separates
// jobs across regenerated snapshots; suffix forces a new job for admin retries.
func EnqueueJob(ctx context.Context, queue jobs.Store, year int, studentID string, filmVersion, calcVersion int, suffix string, now time.Time) (*jobs.Job, error) {
	if queue == nil {
		return nil, errors.New("wrappedfilm: job queue is not configured")
	}
	if year < 2000 || year > 2100 {
		return nil, fmt.Errorf("wrappedfilm: invalid year %d", year)
	}
	studentID = strings.TrimSpace(studentID)
	if studentID == "" {
		return nil, errors.New("wrappedfilm: student id is required")
	}
	if filmVersion <= 0 {
		filmVersion = FilmVersion
	}
	payload, err := json.Marshal(JobPayload{Year: year, FilmVersion: filmVersion, Scope: JobScopePersonal})
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: marshal job payload: %w", err)
	}
	key := fmt.Sprintf("wrapped-film:%d:v%d:c%d", year, filmVersion, calcVersion)
	if suffix != "" {
		key += ":" + suffix
	}
	if now.IsZero() {
		now = time.Now()
	}
	return queue.Enqueue(ctx, jobs.EnqueueRequest{
		StudentID:      studentID,
		Kind:           JobKind,
		IdempotencyKey: key,
		Payload:        payload,
		MaxAttempts:    jobsMaxAttempts,
		RunAfter:       now,
	})
}

// EnqueuePublicJob enqueues a privacy-scoped public share film render. The
// fingerprint is part of the idempotency key so changed sections or privacy
// settings produce a fresh job instead of reusing an older render.
func EnqueuePublicJob(ctx context.Context, queue jobs.Store, year int, studentID string, filmVersion, calcVersion int, fingerprint, suffix string, now time.Time) (*jobs.Job, error) {
	if queue == nil {
		return nil, errors.New("wrappedfilm: job queue is not configured")
	}
	if year < 2000 || year > 2100 {
		return nil, fmt.Errorf("wrappedfilm: invalid year %d", year)
	}
	studentID = strings.TrimSpace(studentID)
	if studentID == "" {
		return nil, errors.New("wrappedfilm: student id is required")
	}
	fingerprint = strings.TrimSpace(fingerprint)
	if fingerprint == "" {
		return nil, errors.New("wrappedfilm: public share fingerprint is required")
	}
	if filmVersion <= 0 {
		filmVersion = FilmVersion
	}
	payload, err := json.Marshal(JobPayload{
		Year:             year,
		FilmVersion:      filmVersion,
		Scope:            JobScopePublic,
		ShareFingerprint: fingerprint,
	})
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: marshal public job payload: %w", err)
	}
	key := fmt.Sprintf("wrapped-film:%d:v%d:c%d:public:%s", year, filmVersion, calcVersion, fingerprint[:minInt(len(fingerprint), 16)])
	if suffix != "" {
		key += ":" + suffix
	}
	if now.IsZero() {
		now = time.Now()
	}
	return queue.Enqueue(ctx, jobs.EnqueueRequest{
		StudentID:      studentID,
		Kind:           JobKind,
		IdempotencyKey: key,
		Payload:        payload,
		MaxAttempts:    jobsMaxAttempts,
		RunAfter:       now,
	})
}

// PublicFilmFingerprint hashes the rendered public film model. It changes when
// approved sections, privacy scrubbing or the underlying snapshot content
// changes, which invalidates cached public artifacts.
func PublicFilmFingerprint(model wrapped.FilmModel) string {
	raw, err := json.Marshal(model)
	if err != nil {
		// FilmModel is plain data and always marshals; keep a deterministic
		// fallback rather than panicking in request paths.
		raw = []byte(fmt.Sprintf("%+v", model))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (h *Handler) now() time.Time {
	if h != nil && h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Handler) expectedFilmVersion(payloadVersion int) (int, error) {
	expected := h.FilmVersion
	if expected <= 0 {
		expected = FilmVersion
	}
	if payloadVersion <= 0 {
		payloadVersion = expected
	}
	if payloadVersion != expected {
		return 0, fmt.Errorf("wrappedfilm: unsupported film version %d (worker renders v%d)", payloadVersion, expected)
	}
	return expected, nil
}

// Handle is the jobs.Handler implementation for wrapped.film.render.
func (h *Handler) Handle(ctx context.Context, job jobs.Job) error {
	if h == nil || h.Store == nil {
		return errors.New("wrappedfilm: wrapped store is not configured")
	}
	if h.Renderer == nil {
		return errors.New("wrappedfilm: renderer is not configured")
	}
	if h.Artifacts == nil {
		return errors.New("wrappedfilm: artifact store is not configured")
	}
	var payload JobPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return fmt.Errorf("wrappedfilm: decode job payload: %w", err)
	}
	if payload.Year < 2000 || payload.Year > 2100 {
		return fmt.Errorf("wrappedfilm: invalid job year %d", payload.Year)
	}
	filmVersion, err := h.expectedFilmVersion(payload.FilmVersion)
	if err != nil {
		return err
	}
	studentID := strings.TrimSpace(job.StudentID)
	if studentID == "" {
		return errors.New("wrappedfilm: job has no student id")
	}
	if payload.Scope == JobScopePublic {
		return h.handlePublic(ctx, payload, studentID, filmVersion)
	}
	return h.handlePersonal(ctx, payload, studentID, filmVersion)
}

func (h *Handler) handlePersonal(ctx context.Context, payload JobPayload, studentID string, filmVersion int) error {
	snap, err := h.Store.GetWrappedSnapshot(payload.Year, studentID)
	if err != nil {
		return fmt.Errorf("wrappedfilm: load snapshot: %w", err)
	}
	if snap == nil {
		return fmt.Errorf("wrappedfilm: snapshot not found for %d/%s", payload.Year, studentID)
	}
	var modelPayload wrapped.Payload
	if err := json.Unmarshal([]byte(snap.PayloadJSON), &modelPayload); err != nil {
		return h.failAndReturn(studentID, payload.Year, filmVersion, snap.CalculationVersion,
			fmt.Errorf("wrappedfilm: decode snapshot payload: %w", err))
	}
	model := wrapped.BuildFilmModel(modelPayload)
	if !model.Eligible {
		return h.failAndReturn(studentID, payload.Year, filmVersion, snap.CalculationVersion,
			errors.New("wrappedfilm: snapshot is not eligible for a film"))
	}

	now := h.now()
	video, err := h.Store.GetWrappedVideo(payload.Year, studentID, filmVersion)
	if err != nil {
		return fmt.Errorf("wrappedfilm: load video row: %w", err)
	}
	if video == nil {
		video = &storage.WrappedVideo{
			Year:        payload.Year,
			StudentID:   studentID,
			FilmVersion: filmVersion,
			CreatedAt:   now,
		}
	}
	video.CalculationVersion = snap.CalculationVersion
	video.Status = storage.WrappedVideoStatusRendering
	video.Attempts++
	video.Error = ""
	video.UpdatedAt = now
	if err := h.Store.UpsertWrappedVideo(*video); err != nil {
		return fmt.Errorf("wrappedfilm: mark rendering: %w", err)
	}

	result, err := h.Renderer.Render(ctx, model)
	if err != nil {
		return h.recordFailure(video, err)
	}
	if result == nil || len(result.Film) == 0 {
		return h.recordFailure(video, errors.New("wrappedfilm: renderer returned an empty film"))
	}
	if len(result.Poster) == 0 {
		return h.recordFailure(video, errors.New("wrappedfilm: renderer returned an empty poster"))
	}

	filmKey := ArtifactKey(studentID, payload.Year, filmVersion, ArtifactKindFilm)
	posterKey := ArtifactKey(studentID, payload.Year, filmVersion, ArtifactKindPoster)
	if _, err := h.Artifacts.Put(ctx, filmKey, bytes.NewReader(result.Film), "video/mp4"); err != nil {
		return h.recordFailure(video, fmt.Errorf("wrappedfilm: upload film: %w", err))
	}
	if _, err := h.Artifacts.Put(ctx, posterKey, bytes.NewReader(result.Poster), "image/png"); err != nil {
		return h.recordFailure(video, fmt.Errorf("wrappedfilm: upload poster: %w", err))
	}

	sum := sha256.Sum256(result.Film)
	now = h.now()
	video.Status = storage.WrappedVideoStatusReady
	video.FilmObjectID = filmKey.ID
	video.PosterObjectID = posterKey.ID
	video.DurationMS = result.DurationMS
	video.Width = result.Width
	video.Height = result.Height
	video.Bytes = int64(len(result.Film))
	video.Checksum = hex.EncodeToString(sum[:])
	video.Error = ""
	video.RenderedAt = now
	video.UpdatedAt = now
	if err := h.Store.UpsertWrappedVideo(*video); err != nil {
		return fmt.Errorf("wrappedfilm: mark ready: %w", err)
	}
	return nil
}

func (h *Handler) handlePublic(ctx context.Context, payload JobPayload, studentID string, filmVersion int) error {
	fingerprint := strings.TrimSpace(payload.ShareFingerprint)
	if fingerprint == "" {
		return errors.New("wrappedfilm: public job is missing share fingerprint")
	}
	snap, err := h.Store.GetWrappedSnapshot(payload.Year, studentID)
	if err != nil {
		return fmt.Errorf("wrappedfilm: load snapshot: %w", err)
	}
	if snap == nil {
		return nil
	}
	if !snap.ShareEnabled || strings.TrimSpace(snap.ShareToken) == "" {
		return h.supersedePublic(studentID, payload.Year, filmVersion, fingerprint, "share link disabled")
	}
	campaign, err := h.Store.GetWrappedCampaign(payload.Year)
	if err != nil {
		return fmt.Errorf("wrappedfilm: load campaign: %w", err)
	}
	if campaign == nil || campaign.Status != wrapped.CampaignStatusPublished {
		return h.supersedePublic(studentID, payload.Year, filmVersion, fingerprint, "campaign not published")
	}
	modelPayload, err := h.publicPayload(afterSnapshotPayload(snap.PayloadJSON))
	if err != nil {
		return h.failPublic(studentID, payload.Year, filmVersion, snap.CalculationVersion, fingerprint,
			fmt.Errorf("wrappedfilm: decode snapshot payload: %w", err))
	}
	model, err := h.publicModel(modelPayload, snap, studentID)
	if err != nil {
		return h.failPublic(studentID, payload.Year, filmVersion, snap.CalculationVersion, fingerprint, err)
	}
	liveFingerprint := PublicFilmFingerprint(model)
	if liveFingerprint != fingerprint {
		// Another job with the current share configuration owns the row.
		return nil
	}
	if !model.Eligible {
		return h.failPublic(studentID, payload.Year, filmVersion, snap.CalculationVersion, fingerprint,
			errors.New("wrappedfilm: snapshot is not eligible for a public film"))
	}

	now := h.now()
	video, err := h.Store.GetWrappedPublicVideo(payload.Year, studentID, filmVersion)
	if err != nil {
		return fmt.Errorf("wrappedfilm: load public video row: %w", err)
	}
	if video != nil && video.ShareFingerprint != "" && video.ShareFingerprint != fingerprint {
		return nil
	}
	if video == nil {
		video = &storage.WrappedPublicVideo{
			Year:        payload.Year,
			StudentID:   studentID,
			FilmVersion: filmVersion,
			CreatedAt:   now,
		}
	}
	video.CalculationVersion = snap.CalculationVersion
	video.ShareFingerprint = fingerprint
	video.Status = storage.WrappedVideoStatusRendering
	video.Attempts++
	video.Error = ""
	video.UpdatedAt = now
	if err := h.Store.UpsertWrappedPublicVideo(*video); err != nil {
		return fmt.Errorf("wrappedfilm: mark public rendering: %w", err)
	}

	result, err := h.Renderer.Render(ctx, model)
	if err != nil {
		return h.recordPublicFailure(video, err)
	}
	if result == nil || len(result.Film) == 0 {
		return h.recordPublicFailure(video, errors.New("wrappedfilm: renderer returned an empty film"))
	}
	if len(result.Poster) == 0 {
		return h.recordPublicFailure(video, errors.New("wrappedfilm: renderer returned an empty poster"))
	}

	// Revalidate the live share configuration and privacy before publishing
	// the finished artifact. A section toggle, revocation or privacy opt-out
	// during rendering invalidates this render.
	current, err := h.currentPublicFingerprint(payload.Year, studentID)
	if err != nil {
		return h.recordPublicFailure(video, err)
	}
	if current == "" || current != fingerprint {
		return h.supersedePublic(studentID, payload.Year, filmVersion, fingerprint, "share configuration changed while rendering")
	}

	filmKey := PublicArtifactKey(studentID, payload.Year, filmVersion, fingerprint, ArtifactKindFilm)
	posterKey := PublicArtifactKey(studentID, payload.Year, filmVersion, fingerprint, ArtifactKindPoster)
	if _, err := h.Artifacts.Put(ctx, filmKey, bytes.NewReader(result.Film), "video/mp4"); err != nil {
		return h.recordPublicFailure(video, fmt.Errorf("wrappedfilm: upload public film: %w", err))
	}
	if _, err := h.Artifacts.Put(ctx, posterKey, bytes.NewReader(result.Poster), "image/png"); err != nil {
		return h.recordPublicFailure(video, fmt.Errorf("wrappedfilm: upload public poster: %w", err))
	}

	again, err := h.Store.GetWrappedPublicVideo(payload.Year, studentID, filmVersion)
	if err == nil && again != nil && again.ShareFingerprint != "" && again.ShareFingerprint != fingerprint {
		return nil
	}
	sum := sha256.Sum256(result.Film)
	now = h.now()
	video.Status = storage.WrappedVideoStatusReady
	video.FilmObjectID = filmKey.ID
	video.PosterObjectID = posterKey.ID
	video.DurationMS = result.DurationMS
	video.Width = result.Width
	video.Height = result.Height
	video.Bytes = int64(len(result.Film))
	video.Checksum = hex.EncodeToString(sum[:])
	video.Error = ""
	video.RenderedAt = now
	video.UpdatedAt = now
	if err := h.Store.UpsertWrappedPublicVideo(*video); err != nil {
		return fmt.Errorf("wrappedfilm: mark public ready: %w", err)
	}
	return nil
}

func afterSnapshotPayload(raw string) []byte {
	return []byte(raw)
}

func (h *Handler) publicPayload(raw []byte) (wrapped.Payload, error) {
	var p wrapped.Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	return p, nil
}

// publicModel applies the live privacy setting and builds the same scrubbed
// share projection served by the public API, then converts it to a film model.
func (h *Handler) publicModel(p wrapped.Payload, snap *storage.WrappedSnapshot, studentID string) (wrapped.FilmModel, error) {
	if h.Privacy != nil {
		privacy, err := h.Privacy(studentID)
		if err != nil {
			return wrapped.FilmModel{}, fmt.Errorf("wrappedfilm: read privacy: %w", err)
		}
		p.Identity.LeaderboardPrivacy = privacy
		if privacy == "hidden" {
			p.Competitive.HiddenByPrivacy = true
		}
	}
	pub := wrapped.BuildPublicSharePayload(p, snap.ShareApprovedSections, studentID)
	return wrapped.BuildPublicFilmModel(pub), nil
}

// currentPublicFingerprint returns the fingerprint for the live share state, or
// an empty string when the share link is disabled, revoked or unpublished.
func (h *Handler) currentPublicFingerprint(year int, studentID string) (string, error) {
	snap, err := h.Store.GetWrappedSnapshot(year, studentID)
	if err != nil {
		return "", fmt.Errorf("wrappedfilm: reload snapshot: %w", err)
	}
	if snap == nil || !snap.ShareEnabled || strings.TrimSpace(snap.ShareToken) == "" {
		return "", nil
	}
	campaign, err := h.Store.GetWrappedCampaign(year)
	if err != nil {
		return "", fmt.Errorf("wrappedfilm: reload campaign: %w", err)
	}
	if campaign == nil || campaign.Status != wrapped.CampaignStatusPublished {
		return "", nil
	}
	p, err := h.publicPayload(afterSnapshotPayload(snap.PayloadJSON))
	if err != nil {
		return "", fmt.Errorf("wrappedfilm: decode snapshot payload: %w", err)
	}
	model, err := h.publicModel(p, snap, studentID)
	if err != nil {
		return "", err
	}
	if !model.Eligible {
		return "", nil
	}
	return PublicFilmFingerprint(model), nil
}

func (h *Handler) failPublic(studentID string, year, filmVersion, calcVersion int, fingerprint string, cause error) error {
	now := h.now()
	video, err := h.Store.GetWrappedPublicVideo(year, studentID, filmVersion)
	if err != nil {
		return cause
	}
	if video != nil && video.ShareFingerprint != "" && video.ShareFingerprint != fingerprint {
		return cause
	}
	if video == nil {
		video = &storage.WrappedPublicVideo{
			Year:        year,
			StudentID:   studentID,
			FilmVersion: filmVersion,
			CreatedAt:   now,
		}
	}
	video.CalculationVersion = calcVersion
	video.ShareFingerprint = fingerprint
	video.Status = storage.WrappedVideoStatusFailed
	video.Attempts++
	video.Error = jobs.CleanReason(cause.Error())
	video.UpdatedAt = now
	_ = h.Store.UpsertWrappedPublicVideo(*video)
	return cause
}

func (h *Handler) recordPublicFailure(video *storage.WrappedPublicVideo, cause error) error {
	now := h.now()
	video.Status = storage.WrappedVideoStatusFailed
	video.Error = jobs.CleanReason(cause.Error())
	video.UpdatedAt = now
	if err := h.Store.UpsertWrappedPublicVideo(*video); err != nil {
		return fmt.Errorf("%v (also failed to persist public video error: %w)", cause, err)
	}
	return cause
}

// supersedePublic marks a matching row failed so a later share update can queue
// a fresh render, while leaving rows already claimed by a newer fingerprint alone.
func (h *Handler) supersedePublic(studentID string, year, filmVersion int, fingerprint, reason string) error {
	current, err := h.Store.GetWrappedPublicVideo(year, studentID, filmVersion)
	if err != nil || current == nil || (current.ShareFingerprint != "" && current.ShareFingerprint != fingerprint) {
		return nil
	}
	if current.Status == storage.WrappedVideoStatusReady || current.Status == storage.WrappedVideoStatusFailed {
		return nil
	}
	current.Status = storage.WrappedVideoStatusFailed
	current.Error = jobs.CleanReason(reason)
	current.UpdatedAt = h.now()
	_ = h.Store.UpsertWrappedPublicVideo(*current)
	return nil
}

func (h *Handler) failAndReturn(studentID string, year, filmVersion, calcVersion int, cause error) error {
	now := h.now()
	video, err := h.Store.GetWrappedVideo(year, studentID, filmVersion)
	if err != nil {
		return cause
	}
	if video == nil {
		video = &storage.WrappedVideo{
			Year:        year,
			StudentID:   studentID,
			FilmVersion: filmVersion,
			CreatedAt:   now,
		}
	}
	video.CalculationVersion = calcVersion
	video.Status = storage.WrappedVideoStatusFailed
	video.Attempts++
	video.Error = jobs.CleanReason(cause.Error())
	video.UpdatedAt = now
	_ = h.Store.UpsertWrappedVideo(*video)
	return cause
}

func (h *Handler) recordFailure(video *storage.WrappedVideo, cause error) error {
	now := h.now()
	video.Status = storage.WrappedVideoStatusFailed
	video.Error = jobs.CleanReason(cause.Error())
	video.UpdatedAt = now
	if err := h.Store.UpsertWrappedVideo(*video); err != nil {
		return fmt.Errorf("%v (also failed to persist video error: %w)", cause, err)
	}
	return cause
}

// ArtifactTenant returns the blob tenant key for a learner. Most student IDs
// already match the blob key pattern; unusual IDs are hashed to stay valid.
func ArtifactTenant(studentID string) string {
	probe := blobs.Key{TenantID: studentID, State: blobs.StateLibrary, ID: "wrapped-probe"}
	if err := probe.Validate(); err == nil {
		return studentID
	}
	sum := sha256.Sum256([]byte(studentID))
	return hex.EncodeToString(sum[:])
}

// ArtifactKey is the deterministic blob key for one learner's film or poster.
func ArtifactKey(studentID string, year, filmVersion int, kind string) blobs.Key {
	if kind != ArtifactKindFilm && kind != ArtifactKindPoster {
		kind = ArtifactKindFilm
	}
	return blobs.Key{
		TenantID: ArtifactTenant(studentID),
		State:    blobs.StateLibrary,
		ID:       fmt.Sprintf("wrapped-%d-v%d-%s", year, filmVersion, kind),
	}
}

// PublicArtifactKey is the content-addressed blob key for a privacy-scoped
// public share film. The fingerprint prefix separates renders produced from
// different approved section sets so stale artifacts cannot be served.
func PublicArtifactKey(studentID string, year, filmVersion int, fingerprint, kind string) blobs.Key {
	if kind != ArtifactKindFilm && kind != ArtifactKindPoster {
		kind = ArtifactKindFilm
	}
	fp := strings.TrimSpace(fingerprint)
	if len(fp) > 12 {
		fp = fp[:12]
	}
	if fp == "" {
		fp = "unknown"
	}
	return blobs.Key{
		TenantID: ArtifactTenant(studentID),
		State:    blobs.StateLibrary,
		ID:       fmt.Sprintf("wrapped-public-%d-v%d-%s-%s", year, filmVersion, fp, kind),
	}
}
