package wrappedfilm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chuma-beep/mathua/internal/blobs"
	"github.com/chuma-beep/mathua/internal/jobs"
	"github.com/chuma-beep/mathua/internal/storage"
	"github.com/chuma-beep/mathua/internal/wrapped"
)

type fakeRenderer struct {
	result *Result
	err    error
	calls  int
}

func (f *fakeRenderer) Render(_ context.Context, _ wrapped.FilmModel) (*Result, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

func newFilmTestEnv(t *testing.T) (*storage.SQLiteStore, blobs.Store, time.Time, string) {
	t.Helper()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "wrapped.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	student, err := store.CreateUser("Test Learner", "test_learner", "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	studentID := student.ID
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := store.Wrapped().UpsertWrappedCampaign(storage.WrappedCampaign{
		Year:               2026,
		Status:             "frozen",
		CalculationVersion: wrapped.CalculationVersion,
		WindowStart:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		WindowEnd:          now,
		FrozenAt:           now,
		UpdatedAt:          now,
	}); err != nil {
		t.Fatalf("UpsertWrappedCampaign: %v", err)
	}
	payload := wrapped.Payload{
		Year:               2026,
		CalculationVersion: wrapped.CalculationVersion,
		Eligibility:        wrapped.EligibilityFull,
		Identity: wrapped.IdentitySummary{
			DisplayName: "Test Learner",
			Username:    "test",
		},
		Headline: wrapped.HeadlineStats{
			NetXP:             1200,
			TotalAttempts:     24,
			CorrectAttempts:   20,
			AccuracyPct:       83.3,
			ConceptsMastered:  4,
			ActiveDays:        8,
			DaysMetDailyGoal:  6,
			LongestStreakDays: 4,
			ConsistencyPct:    2.2,
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	if _, err := store.Wrapped().SaveWrappedSnapshot(storage.WrappedSnapshot{
		Year:               2026,
		StudentID:          studentID,
		CalculationVersion: wrapped.CalculationVersion,
		Eligibility:        wrapped.EligibilityFull,
		PayloadJSON:        string(raw),
		ComputedAt:         now,
		UpdatedAt:          now,
	}); err != nil {
		t.Fatalf("SaveWrappedSnapshot: %v", err)
	}
	artifactStore, err := blobs.NewLocalStore(t.TempDir(), blobs.Limits{MaxSize: 64 << 20})
	if err != nil {
		t.Fatalf("NewLocalStore: %v", err)
	}
	return store, artifactStore, now, studentID
}

func TestHandlerRendersAndStoresArtifacts(t *testing.T) {
	store, artifactStore, now, studentID := newFilmTestEnv(t)
	renderer := &fakeRenderer{result: &Result{
		Film:       []byte("fake-mp4-bytes"),
		Poster:     []byte("fake-poster-bytes"),
		DurationMS: 35567,
		Width:      1080,
		Height:     1920,
	}}
	handler := &Handler{
		Store:       store.Wrapped(),
		Renderer:    renderer,
		Artifacts:   artifactStore,
		FilmVersion: FilmVersion,
		Now:         func() time.Time { return now },
	}
	queue := store.Jobs()
	job, err := EnqueueJob(context.Background(), queue, 2026, studentID, 1, wrapped.CalculationVersion, "", now)
	if err != nil {
		t.Fatalf("EnqueueJob: %v", err)
	}
	if job.Kind != JobKind || !strings.Contains(job.IdempotencyKey, "wrapped-film:2026:v1") {
		t.Fatalf("unexpected enqueued job: %+v", job)
	}
	worker, err := jobs.NewWorker(queue, jobs.WorkerOptions{
		WorkerID:     "wrapped-film-test",
		Handlers:     map[string]jobs.Handler{JobKind: handler.Handle},
		Lease:        time.Minute,
		PollInterval: time.Second,
		JobTimeout:   30 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	claimed, err := worker.RunOnce(context.Background())
	if err != nil || !claimed {
		t.Fatalf("RunOnce = %v, %v; want true, nil", claimed, err)
	}
	if renderer.calls != 1 {
		t.Fatalf("renderer calls = %d, want 1", renderer.calls)
	}
	video, err := store.Wrapped().GetWrappedVideo(2026, studentID, 1)
	if err != nil || video == nil {
		t.Fatalf("GetWrappedVideo: %v, %v", video, err)
	}
	if video.Status != storage.WrappedVideoStatusReady || video.FilmObjectID == "" || video.PosterObjectID == "" {
		t.Fatalf("unexpected video row: %+v", video)
	}
	if video.Bytes != int64(len("fake-mp4-bytes")) || video.DurationMS != 35567 ||
		video.Width != 1080 || video.Height != 1920 || video.Checksum == "" || video.Error != "" {
		t.Fatalf("unexpected video metadata: %+v", video)
	}
	for kind, want := range map[string]string{
		ArtifactKindFilm:   "fake-mp4-bytes",
		ArtifactKindPoster: "fake-poster-bytes",
	} {
		key := ArtifactKey(studentID, 2026, 1, kind)
		if err := key.Validate(); err != nil {
			t.Fatalf("ArtifactKey(%s) invalid: %v", kind, err)
		}
		rc, _, err := artifactStore.Open(context.Background(), key)
		if err != nil {
			t.Fatalf("open %s artifact: %v", kind, err)
		}
		got, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			t.Fatalf("read %s artifact: %v", kind, readErr)
		}
		if string(got) != want {
			t.Fatalf("%s artifact = %q, want %q", kind, got, want)
		}
	}
}

func TestHandlerMarksFailureAndRetrySucceeds(t *testing.T) {
	store, artifactStore, now, studentID := newFilmTestEnv(t)
	renderer := &fakeRenderer{err: errors.New("render exploded")}
	handler := &Handler{
		Store:       store.Wrapped(),
		Renderer:    renderer,
		Artifacts:   artifactStore,
		FilmVersion: FilmVersion,
		Now:         func() time.Time { return now },
	}
	queue := store.Jobs()
	if _, err := EnqueueJob(context.Background(), queue, 2026, studentID, 1, wrapped.CalculationVersion, "", now); err != nil {
		t.Fatalf("EnqueueJob: %v", err)
	}
	worker, err := jobs.NewWorker(queue, jobs.WorkerOptions{
		WorkerID:     "wrapped-film-test",
		Handlers:     map[string]jobs.Handler{JobKind: handler.Handle},
		Lease:        time.Minute,
		PollInterval: time.Second,
		JobTimeout:   30 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	claimed, err := worker.RunOnce(context.Background())
	if err != nil || !claimed {
		t.Fatalf("RunOnce = %v, %v; want true, nil", claimed, err)
	}
	video, err := store.Wrapped().GetWrappedVideo(2026, studentID, 1)
	if err != nil || video == nil {
		t.Fatalf("GetWrappedVideo: %v, %v", video, err)
	}
	if video.Status != storage.WrappedVideoStatusFailed || !strings.Contains(video.Error, "render exploded") {
		t.Fatalf("expected failed video with error, got %+v", video)
	}

	renderer.err = nil
	renderer.result = &Result{
		Film:       []byte("retry-mp4"),
		Poster:     []byte("retry-poster"),
		DurationMS: 35567,
		Width:      1080,
		Height:     1920,
	}
	retryJob, err := EnqueueJob(context.Background(), queue, 2026, studentID, 1, wrapped.CalculationVersion, "retry-1", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("retry EnqueueJob: %v", err)
	}
	if err := handler.Handle(context.Background(), *retryJob); err != nil {
		t.Fatalf("handler.Handle retry: %v", err)
	}
	video, err = store.Wrapped().GetWrappedVideo(2026, studentID, 1)
	if err != nil || video == nil {
		t.Fatalf("GetWrappedVideo after retry: %v, %v", video, err)
	}
	if video.Status != storage.WrappedVideoStatusReady || video.Error != "" || video.Bytes != int64(len("retry-mp4")) {
		t.Fatalf("unexpected retry video row: %+v", video)
	}
}

func TestArtifactKeySanitizesTenant(t *testing.T) {
	key := ArtifactKey("../student:with/slash", 2026, 1, ArtifactKindFilm)
	if err := key.Validate(); err != nil {
		t.Fatalf("sanitized key invalid: %v", err)
	}
	if strings.Contains(key.TenantID, "/") || strings.Contains(key.TenantID, ":") {
		t.Fatalf("tenant not sanitized: %q", key.TenantID)
	}
	if key.State != blobs.StateLibrary || key.ID != "wrapped-2026-v1-film" {
		t.Fatalf("unexpected key: %+v", key)
	}
}

func enableTestShare(t *testing.T, store *storage.SQLiteStore, studentID string, sections []string) {
	t.Helper()
	if _, err := store.Wrapped().UpdateWrappedShare(2026, studentID, true, "share-token-test", sections); err != nil {
		t.Fatalf("UpdateWrappedShare: %v", err)
	}
	camp, err := store.Wrapped().GetWrappedCampaign(2026)
	if err != nil || camp == nil {
		t.Fatalf("GetWrappedCampaign: %v %v", camp, err)
	}
	camp.Status = wrapped.CampaignStatusPublished
	if _, err := store.Wrapped().UpsertWrappedCampaign(*camp); err != nil {
		t.Fatalf("publish campaign: %v", err)
	}
}

func publicModelFromSnapshot(t *testing.T, store *storage.SQLiteStore, studentID string) (wrapped.FilmModel, string) {
	t.Helper()
	snap, err := store.Wrapped().GetWrappedSnapshot(2026, studentID)
	if err != nil || snap == nil {
		t.Fatalf("GetWrappedSnapshot: %v %v", snap, err)
	}
	p, err := wrapped.ParsePayload(snap.PayloadJSON)
	if err != nil {
		t.Fatalf("ParsePayload: %v", err)
	}
	pub := wrapped.BuildPublicSharePayload(p, snap.ShareApprovedSections, studentID)
	model := wrapped.BuildPublicFilmModel(pub)
	return model, PublicFilmFingerprint(model)
}

func TestHandlerRendersPublicShareFilmAndArtifacts(t *testing.T) {
	store, artifactStore, now, studentID := newFilmTestEnv(t)
	enableTestShare(t, store, studentID, []string{"headline"})
	_, fp := publicModelFromSnapshot(t, store, studentID)
	renderer := &fakeRenderer{result: &Result{
		Film: []byte("public-mp4"), Poster: []byte("public-poster"), DurationMS: 35567, Width: 1080, Height: 1920,
	}}
	handler := &Handler{
		Store: store.Wrapped(), Renderer: renderer, Artifacts: artifactStore, FilmVersion: FilmVersion,
		Now: func() time.Time { return now },
	}
	queue := store.Jobs()
	job, err := EnqueuePublicJob(context.Background(), queue, 2026, studentID, 1, wrapped.CalculationVersion, fp, "", now)
	if err != nil {
		t.Fatalf("EnqueuePublicJob: %v", err)
	}
	if !strings.Contains(job.IdempotencyKey, ":public:"+fp[:16]) {
		t.Fatalf("idempotency key missing public fingerprint: %q", job.IdempotencyKey)
	}
	if err := handler.Handle(context.Background(), *job); err != nil {
		t.Fatalf("Handle public: %v", err)
	}
	video, err := store.Wrapped().GetWrappedPublicVideo(2026, studentID, 1)
	if err != nil || video == nil {
		t.Fatalf("GetWrappedPublicVideo: %v %v", video, err)
	}
	if video.Status != storage.WrappedVideoStatusReady || video.ShareFingerprint != fp ||
		video.FilmObjectID == "" || video.PosterObjectID == "" || video.Bytes != int64(len("public-mp4")) {
		t.Fatalf("unexpected public video row: %+v", video)
	}
	for kind, want := range map[string]string{ArtifactKindFilm: "public-mp4", ArtifactKindPoster: "public-poster"} {
		key := PublicArtifactKey(studentID, 2026, 1, fp, kind)
		if err := key.Validate(); err != nil {
			t.Fatalf("PublicArtifactKey(%s) invalid: %v", kind, err)
		}
		rc, _, err := artifactStore.Open(context.Background(), key)
		if err != nil {
			t.Fatalf("open public %s artifact: %v", kind, err)
		}
		got, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil || string(got) != want {
			t.Fatalf("public %s artifact = %q err=%v, want %q", kind, got, readErr, want)
		}
	}
}

func TestPublicRenderSupersededWhenShareSectionsOrPrivacyChange(t *testing.T) {
	store, artifactStore, now, studentID := newFilmTestEnv(t)
	enableTestShare(t, store, studentID, []string{"headline"})
	_, fp := publicModelFromSnapshot(t, store, studentID)
	renderer := &fakeRenderer{result: &Result{
		Film: []byte("stale-mp4"), Poster: []byte("stale-poster"), DurationMS: 1000, Width: 1080, Height: 1920,
	}}
	handler := &Handler{
		Store: store.Wrapped(), Renderer: renderer, Artifacts: artifactStore, FilmVersion: FilmVersion,
		Now: func() time.Time { return now },
	}
	queue := store.Jobs()
	job, err := EnqueuePublicJob(context.Background(), queue, 2026, studentID, 1, wrapped.CalculationVersion, fp, "", now)
	if err != nil {
		t.Fatalf("EnqueuePublicJob: %v", err)
	}
	// Change approved sections before the job runs. The old fingerprint job must
	// complete without rendering or writing an artifact row.
	if _, err := store.Wrapped().UpdateWrappedShare(2026, studentID, true, "share-token-test", []string{"domains"}); err != nil {
		t.Fatalf("UpdateWrappedShare sections: %v", err)
	}
	if err := handler.Handle(context.Background(), *job); err != nil {
		t.Fatalf("Handle stale public job: %v", err)
	}
	if renderer.calls != 0 {
		t.Fatalf("stale job rendered %d times, want 0", renderer.calls)
	}
	if row, _ := store.Wrapped().GetWrappedPublicVideo(2026, studentID, 1); row != nil {
		t.Fatalf("stale job wrote public row: %+v", row)
	}
	// Render the current fingerprint, then simulate a privacy change during render.
	_, fp2 := publicModelFromSnapshot(t, store, studentID)
	handler.Privacy = func(string) (string, error) { return "named", nil }
	job2, err := EnqueuePublicJob(context.Background(), queue, 2026, studentID, 1, wrapped.CalculationVersion, fp2, "second", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("EnqueuePublicJob second: %v", err)
	}
	// Privacy flips to hidden right before Handle; the job's fingerprint is stale.
	handler.Privacy = func(string) (string, error) { return "hidden", nil }
	if err := handler.Handle(context.Background(), *job2); err != nil {
		t.Fatalf("Handle privacy-changed public job: %v", err)
	}
	if renderer.calls != 0 {
		t.Fatalf("privacy-changed job rendered %d times, want 0", renderer.calls)
	}
	if row, _ := store.Wrapped().GetWrappedPublicVideo(2026, studentID, 1); row != nil {
		t.Fatalf("privacy-changed job wrote public row: %+v", row)
	}
}

func TestPublicRenderRevokedDuringRenderDoesNotPublishArtifacts(t *testing.T) {
	store, artifactStore, now, studentID := newFilmTestEnv(t)
	enableTestShare(t, store, studentID, []string{"headline"})
	_, fp := publicModelFromSnapshot(t, store, studentID)
	renderer := &revokingRenderer{store: store, studentID: studentID, result: &Result{
		Film: []byte("revoked-mp4"), Poster: []byte("revoked-poster"), DurationMS: 1000, Width: 1080, Height: 1920,
	}}
	handler := &Handler{
		Store: store.Wrapped(), Renderer: renderer, Artifacts: artifactStore, FilmVersion: FilmVersion,
		Now: func() time.Time { return now },
	}
	queue := store.Jobs()
	job, err := EnqueuePublicJob(context.Background(), queue, 2026, studentID, 1, wrapped.CalculationVersion, fp, "", now)
	if err != nil {
		t.Fatalf("EnqueuePublicJob: %v", err)
	}
	if err := handler.Handle(context.Background(), *job); err != nil {
		t.Fatalf("Handle revoked public job: %v", err)
	}
	row, err := store.Wrapped().GetWrappedPublicVideo(2026, studentID, 1)
	if err != nil || row == nil {
		t.Fatalf("GetWrappedPublicVideo: %v %v", row, err)
	}
	if row.Status != storage.WrappedVideoStatusFailed || row.FilmObjectID != "" || row.PosterObjectID != "" {
		t.Fatalf("revoked render must not publish artifacts: %+v", row)
	}
}

type revokingRenderer struct {
	store     *storage.SQLiteStore
	studentID string
	result    *Result
}

func (r *revokingRenderer) Render(_ context.Context, _ wrapped.FilmModel) (*Result, error) {
	if _, err := r.store.Wrapped().UpdateWrappedShare(2026, r.studentID, false, "", []string{"headline"}); err != nil {
		return nil, err
	}
	return r.result, nil
}
