package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chuma-beep/mathua/internal/auth"
	"github.com/chuma-beep/mathua/internal/blobs"
	"github.com/chuma-beep/mathua/internal/concepts"
	"github.com/chuma-beep/mathua/internal/engine"
	"github.com/chuma-beep/mathua/internal/generator"
	"github.com/chuma-beep/mathua/internal/leaderboard"
	"github.com/chuma-beep/mathua/internal/storage"
	"github.com/chuma-beep/mathua/internal/wrapped"
	"github.com/chuma-beep/mathua/internal/wrappedfilm"
)

func filmBatchTestPayload(displayName, username string, eligibility string, activeDays int) string {
	raw, _ := json.Marshal(wrapped.Payload{
		Year:               2026,
		CalculationVersion: wrapped.CalculationVersion,
		Eligibility:        eligibility,
		Identity: wrapped.IdentitySummary{
			DisplayName: displayName,
			Username:    username,
		},
		Headline: wrapped.HeadlineStats{
			NetXP:             1200,
			GrossXP:           1200,
			TotalAttempts:     24,
			CorrectAttempts:   20,
			AccuracyPct:       83.3,
			ConceptsMastered:  4,
			ActiveDays:        activeDays,
			DaysMetDailyGoal:  6,
			LongestStreakDays: 4,
			ConsistencyPct:    2.2,
		},
	})
	return string(raw)
}

func TestAdminWrappedVideoBatchQueuesEligibleRegisteredLearners(t *testing.T) {
	store, err := storage.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	dag, err := concepts.Build([]concepts.Concept{
		{ID: "arith.add", Label: "Addition", Domain: "arithmetic", GradingType: "numeric", MasteryThreshold: concepts.MasteryThreshold{Streak: 3, AvgTimeSeconds: 10}},
	})
	if err != nil {
		t.Fatalf("concepts: %v", err)
	}
	eng := engine.New(store, dag, generator.NewRegistry(), nil, nil)
	t.Cleanup(func() { eng.Close() })
	authSvc := auth.New(store)
	srv := New(eng, store, authSvc, WithJobQueue(store.Jobs(), true))
	mux := http.NewServeMux()
	srv.Register(mux)

	adminTok, admin, err := authSvc.Signup("Grace Hopper", "grace", "Password123!")
	if err != nil {
		t.Fatalf("signup admin: %v", err)
	}
	if _, err := store.SetRoleAudited("cli", admin.ID, storage.RoleOwner); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	eligible, err := store.CreateUser("Ada Lovelace", "ada", "hash")
	if err != nil {
		t.Fatalf("create eligible: %v", err)
	}
	ineligible, err := store.CreateUser("No Activity", "none", "hash")
	if err != nil {
		t.Fatalf("create ineligible: %v", err)
	}
	guest, err := store.ClaimGuestStudent("guest_batch_1", "Guest Learner")
	if err != nil {
		t.Fatalf("guest: %v", err)
	}
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if _, err := store.UpsertWrappedCampaign(storage.WrappedCampaign{
		Year:               2026,
		Status:             "draft",
		CalculationVersion: wrapped.CalculationVersion,
		WindowStart:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		WindowEnd:          now,
		FrozenAt:           now,
		CohortStatsJSON:    "{}",
	}); err != nil {
		t.Fatalf("campaign: %v", err)
	}
	for _, snap := range []storage.WrappedSnapshot{
		{Year: 2026, StudentID: eligible.ID, CalculationVersion: wrapped.CalculationVersion, Eligibility: wrapped.EligibilityFull, PayloadJSON: filmBatchTestPayload("Ada Lovelace", "ada", wrapped.EligibilityFull, 8)},
		{Year: 2026, StudentID: ineligible.ID, CalculationVersion: wrapped.CalculationVersion, Eligibility: wrapped.EligibilityIneligible, PayloadJSON: filmBatchTestPayload("No Activity", "none", wrapped.EligibilityIneligible, 0)},
		{Year: 2026, StudentID: guest.ID, IsGuest: true, CalculationVersion: wrapped.CalculationVersion, Eligibility: wrapped.EligibilityFull, PayloadJSON: filmBatchTestPayload("Guest Learner", "guest", wrapped.EligibilityFull, 4)},
	} {
		if _, err := store.SaveWrappedSnapshot(snap); err != nil {
			t.Fatalf("save snapshot %s: %v", snap.StudentID, err)
		}
	}

	rec := doJSONReq(t, mux, http.MethodPost, "/api/admin/wrapped/videos/batch", adminTok, map[string]any{"year": 2026, "film_version": 1})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("batch status = %d body=%s", rec.Code, rec.Body.String())
	}
	var result wrappedVideoBatchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.TotalSnapshots != 3 || result.EligibleLearners != 1 || result.Queued != 1 ||
		result.SkippedGuest != 1 || result.SkippedIneligible != 1 || result.FailedEnqueue != 0 {
		t.Fatalf("unexpected batch result: %+v", result)
	}
	video, err := store.GetWrappedVideo(2026, eligible.ID, 1)
	if err != nil || video == nil {
		t.Fatalf("get queued video: %v %v", video, err)
	}
	if video.Status != storage.WrappedVideoStatusQueued {
		t.Fatalf("video status = %q, want queued", video.Status)
	}
	job, err := store.Jobs().Claim(context.Background(), "test-worker", time.Now().UTC(), time.Minute)
	if err != nil || job == nil {
		t.Fatalf("claim queued job: %v %v", job, err)
	}
	if job.Kind != wrappedfilm.JobKind || job.StudentID != eligible.ID {
		t.Fatalf("unexpected job: %+v", job)
	}

	// A repeat run skips the learner already queued or rendering.
	rec = doJSONReq(t, mux, http.MethodPost, "/api/admin/wrapped/videos/batch", adminTok, map[string]any{"year": 2026, "film_version": 1})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("second batch status = %d", rec.Code)
	}
	result = wrappedVideoBatchResult{}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode second result: %v", err)
	}
	if result.SkippedActive != 1 || result.Queued != 0 {
		t.Fatalf("second batch result = %+v, want skipped_active=1 queued=0", result)
	}
}

func TestAdminWrappedFreezeAndBatchMaterializeEligibleLearners(t *testing.T) {
	srv, mux, store, authSvc := setupWrappedTestServer(t)
	srv.jobQueue = store.Jobs()
	srv.jobsEnabled = true

	adminTok, admin, err := authSvc.Signup("Grace Hopper", "grace_auto", "Password123!")
	if err != nil {
		t.Fatalf("signup admin: %v", err)
	}
	if _, err := store.SetRoleAudited("cli", admin.ID, storage.RoleOwner); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	full, err := store.CreateUser("Ada Lovelace", "ada_auto", "hash")
	if err != nil {
		t.Fatalf("create full learner: %v", err)
	}
	light, err := store.CreateUser("Light Learner", "light_auto", "hash")
	if err != nil {
		t.Fatalf("create light learner: %v", err)
	}
	ineligible, err := store.CreateUser("No Activity", "none_auto", "hash")
	if err != nil {
		t.Fatalf("create ineligible learner: %v", err)
	}
	guest, err := store.ClaimGuestStudent("guest_auto_1", "Guest Learner")
	if err != nil {
		t.Fatalf("guest: %v", err)
	}

	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	sess, err := store.CreateSession(full.ID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	for i := 0; i < 12; i++ {
		ts := now.Add(-96 * time.Hour).Add(time.Duration(i/3) * 24 * time.Hour)
		if _, err := store.RecordAttempt(storage.AttemptEntry{
			SessionID: sess.ID, StudentID: full.ID, ConceptID: "arith.add",
			Answer: "4", Expected: "4", Correct: true, ElapsedSeconds: 15,
			Timestamp: ts, Source: "practice",
		}); err != nil {
			t.Fatalf("record attempt: %v", err)
		}
	}
	if _, err := store.RecordProductEvent(storage.ProductEvent{
		StudentID:  light.ID,
		Name:       "diagnostic_completed",
		DedupKey:   "wrapped-light-diagnostic",
		OccurredAt: now,
		ConceptID:  "diag.math",
		Source:     "wrapped-test",
	}); err != nil {
		t.Fatalf("diagnostic completion event: %v", err)
	}
	gSess, _ := store.CreateSession(guest.ID)
	if _, err := store.RecordAttempt(storage.AttemptEntry{
		SessionID: gSess.ID, StudentID: guest.ID, ConceptID: "arith.add",
		Answer: "2", Expected: "2", Correct: true, ElapsedSeconds: 10,
		Timestamp: now.Add(-time.Hour), Source: "practice",
	}); err != nil {
		t.Fatalf("record guest attempt: %v", err)
	}

	rec := doJSONReq(t, mux, http.MethodPost, "/api/admin/wrapped/freeze", adminTok, map[string]any{"year": 2026})
	if rec.Code != http.StatusOK {
		t.Fatalf("freeze status = %d body=%s", rec.Code, rec.Body.String())
	}
	var freezeOut struct {
		Materialization wrappedMaterializationResult `json:"materialization"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &freezeOut); err != nil {
		t.Fatalf("decode freeze: %v", err)
	}
	if freezeOut.Materialization.Candidates != 3 || freezeOut.Materialization.Materialized != 3 || freezeOut.Materialization.Failed != 0 {
		t.Fatalf("freeze materialization = %+v, want 3 candidates and 3 materialized", freezeOut.Materialization)
	}
	for _, tc := range []struct {
		id   string
		want string
	}{
		{full.ID, wrapped.EligibilityFull},
		{light.ID, wrapped.EligibilityLight},
		{guest.ID, wrapped.EligibilityLight},
	} {
		snap, err := store.GetWrappedSnapshot(2026, tc.id)
		if err != nil || snap == nil {
			t.Fatalf("snapshot for %s missing after freeze: %v", tc.id, err)
		}
		if snap.Eligibility != tc.want {
			t.Fatalf("snapshot %s eligibility = %q, want %q", tc.id, snap.Eligibility, tc.want)
		}
	}
	if snap, err := store.GetWrappedSnapshot(2026, ineligible.ID); err != nil || snap != nil {
		t.Fatalf("ineligible learner should not be materialized: %+v %v", snap, err)
	}

	rec = doJSONReq(t, mux, http.MethodPost, "/api/admin/wrapped/videos/batch", adminTok, map[string]any{"year": 2026, "film_version": 1})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("batch status = %d body=%s", rec.Code, rec.Body.String())
	}
	var batch wrappedVideoBatchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &batch); err != nil {
		t.Fatalf("decode batch: %v", err)
	}
	if batch.TotalSnapshots != 3 || batch.EligibleLearners != 2 || batch.Queued != 2 || batch.SkippedGuest != 1 || batch.Materialized != 0 {
		t.Fatalf("batch result = %+v, want 2 registered queued and guest skipped", batch)
	}

	// If activity arrives after freeze inside the frozen window, batch
	// materializes it automatically before queueing a render.
	late, err := store.CreateUser("Late Learner", "late_auto", "hash")
	if err != nil {
		t.Fatalf("create late learner: %v", err)
	}
	camp, err := store.GetWrappedCampaign(2026)
	if err != nil || camp == nil {
		t.Fatalf("load campaign: %v %v", camp, err)
	}
	lateSess, _ := store.CreateSession(late.ID)
	if _, err := store.RecordAttempt(storage.AttemptEntry{
		SessionID: lateSess.ID, StudentID: late.ID, ConceptID: "arith.add",
		Answer: "4", Expected: "4", Correct: true, ElapsedSeconds: 15,
		Timestamp: camp.WindowEnd.Add(-time.Hour), Source: "practice",
	}); err != nil {
		t.Fatalf("late attempt: %v", err)
	}
	rec = doJSONReq(t, mux, http.MethodPost, "/api/admin/wrapped/videos/batch", adminTok, map[string]any{"year": 2026, "film_version": 1})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("second batch status = %d body=%s", rec.Code, rec.Body.String())
	}
	batch = wrappedVideoBatchResult{}
	if err := json.Unmarshal(rec.Body.Bytes(), &batch); err != nil {
		t.Fatalf("decode second batch: %v", err)
	}
	if batch.Materialized != 1 || batch.TotalSnapshots != 4 || batch.Queued != 1 || batch.SkippedActive != 2 {
		t.Fatalf("second batch = %+v, want 1 materialized and 1 queued", batch)
	}
	if snap, err := store.GetWrappedSnapshot(2026, late.ID); err != nil || snap == nil || snap.Eligibility != wrapped.EligibilityLight {
		t.Fatalf("late learner snapshot = %+v err=%v, want light", snap, err)
	}
}

func TestWrappedVideoAccountCleanupRemovesArtifacts(t *testing.T) {
	store, err := storage.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	stu, err := store.CreateUser("Delete Me", "delete_me", "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	artifacts, err := blobs.NewLocalStore(t.TempDir(), blobs.Limits{MaxSize: 1 << 20})
	if err != nil {
		t.Fatalf("NewLocalStore: %v", err)
	}
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if err := store.UpsertWrappedVideo(storage.WrappedVideo{
		Year: 2026, StudentID: stu.ID, FilmVersion: 1, CalculationVersion: wrapped.CalculationVersion,
		Status: storage.WrappedVideoStatusReady, FilmObjectID: "wrapped-2026-v1-film", PosterObjectID: "wrapped-2026-v1-poster",
		CreatedAt: now, UpdatedAt: now, RenderedAt: now,
	}); err != nil {
		t.Fatalf("UpsertWrappedVideo: %v", err)
	}
	fp := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	if err := store.UpsertWrappedPublicVideo(storage.WrappedPublicVideo{
		Year: 2026, StudentID: stu.ID, FilmVersion: 1, CalculationVersion: wrapped.CalculationVersion,
		ShareFingerprint: fp, Status: storage.WrappedVideoStatusReady,
		FilmObjectID:   wrappedfilm.PublicArtifactKey(stu.ID, 2026, 1, fp, wrappedfilm.ArtifactKindFilm).ID,
		PosterObjectID: wrappedfilm.PublicArtifactKey(stu.ID, 2026, 1, fp, wrappedfilm.ArtifactKindPoster).ID,
		CreatedAt:      now, UpdatedAt: now, RenderedAt: now,
	}); err != nil {
		t.Fatalf("UpsertWrappedPublicVideo: %v", err)
	}
	for _, kind := range []string{wrappedfilm.ArtifactKindFilm, wrappedfilm.ArtifactKindPoster} {
		key := wrappedfilm.ArtifactKey(stu.ID, 2026, 1, kind)
		if _, err := artifacts.Put(context.Background(), key, strings.NewReader("artifact"), "application/octet-stream"); err != nil {
			t.Fatalf("put %s: %v", kind, err)
		}
		pubKey := wrappedfilm.PublicArtifactKey(stu.ID, 2026, 1, fp, kind)
		if _, err := artifacts.Put(context.Background(), pubKey, strings.NewReader("public-artifact"), "application/octet-stream"); err != nil {
			t.Fatalf("put public %s: %v", kind, err)
		}
	}
	keys := collectWrappedVideoArtifactKeys(store, stu.ID)
	if len(keys) != 4 {
		t.Fatalf("collected keys = %d, want 4", len(keys))
	}
	if deleted := deleteWrappedVideoArtifacts(context.Background(), artifacts, keys); deleted != 4 {
		t.Fatalf("deleted = %d, want 4", deleted)
	}
	for _, key := range keys {
		if _, err := artifacts.Stat(context.Background(), key); !errors.Is(err, blobs.ErrNotFound) {
			t.Fatalf("artifact %s still present: %v", key.String(), err)
		}
	}
}

type staticFilmRenderer struct {
	result *wrappedfilm.Result
}

func (r staticFilmRenderer) Render(context.Context, wrapped.FilmModel) (*wrappedfilm.Result, error) {
	return r.result, nil
}

func TestPublicShareFilmQueueServeAndRevoke(t *testing.T) {
	srv, mux, store, authSvc := setupWrappedTestServer(t)
	artifacts, err := blobs.NewLocalStore(t.TempDir(), blobs.Limits{MaxSize: 64 << 20})
	if err != nil {
		t.Fatalf("NewLocalStore: %v", err)
	}
	srv.wrappedArtifacts = artifacts
	srv.jobQueue = store.Jobs()
	srv.jobsEnabled = true

	learnerTok, learner, err := authSvc.Signup("Ada Lovelace", "ada_public", "Password123!")
	if err != nil {
		t.Fatalf("Signup: %v", err)
	}
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if _, err := store.UpsertWrappedCampaign(storage.WrappedCampaign{
		Year: 2026, Status: wrapped.CampaignStatusPublished, CalculationVersion: wrapped.CalculationVersion,
		WindowStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), WindowEnd: now,
		FrozenAt: now, PublishedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("UpsertWrappedCampaign: %v", err)
	}
	payload := wrapped.Payload{
		Year: 2026, CalculationVersion: wrapped.CalculationVersion, Eligibility: wrapped.EligibilityFull,
		Identity:  wrapped.IdentitySummary{DisplayName: "Ada Lovelace", Username: "ada_public"},
		Headline:  wrapped.HeadlineStats{NetXP: 1200, TotalAttempts: 24, CorrectAttempts: 20, AccuracyPct: 83.3, ConceptsMastered: 4, ActiveDays: 8, DaysMetDailyGoal: 6, LongestStreakDays: 4},
		Archetype: &wrapped.Archetype{ID: "proof_builder", Title: "The Proof Builder", Tagline: "You prove from first principles.", Evidence: "Solved proofs."},
	}
	raw, _ := json.Marshal(payload)
	if _, err := store.SaveWrappedSnapshot(storage.WrappedSnapshot{
		Year: 2026, StudentID: learner.ID, CalculationVersion: wrapped.CalculationVersion,
		Eligibility: wrapped.EligibilityFull, PayloadJSON: string(raw), ComputedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("SaveWrappedSnapshot: %v", err)
	}

	rec := doJSONReq(t, mux, http.MethodPost, "/api/wrapped/share", learnerTok, map[string]any{
		"year": 2026, "enabled": true, "approved_sections": []string{"headline", "archetype"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("enable share = %d: %s", rec.Code, rec.Body.String())
	}
	var shareOut struct {
		Token string                         `json:"token"`
		Video *wrapped.PublicShareVideoState `json:"video"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &shareOut)
	if shareOut.Token == "" || shareOut.Video == nil || shareOut.Video.Status != storage.WrappedVideoStatusQueued {
		t.Fatalf("unexpected share response: %s", rec.Body.String())
	}
	row, err := store.GetWrappedPublicVideo(2026, learner.ID, 1)
	if err != nil || row == nil || row.Status != storage.WrappedVideoStatusQueued || row.ShareFingerprint == "" {
		t.Fatalf("queued public row = %+v err=%v", row, err)
	}
	job, err := store.Jobs().Claim(context.Background(), "public-test-worker", time.Now().UTC().Add(time.Minute), time.Minute)
	if err != nil || job == nil {
		t.Fatalf("claim public job: %v %v", job, err)
	}
	rendererResult := &wrappedfilm.Result{Film: []byte("public-film-bytes"), Poster: []byte("public-poster-bytes"), DurationMS: 35567, Width: 1080, Height: 1920}
	handler := &wrappedfilm.Handler{
		Store: store.Wrapped(), Renderer: staticFilmRenderer{result: rendererResult}, Artifacts: artifacts,
		FilmVersion: wrapped.FilmVersion, Now: time.Now,
		Privacy: func(studentID string) (string, error) {
			raw, err := store.GetSettings(studentID)
			if err != nil {
				return "", err
			}
			return leaderboard.Privacy(raw), nil
		},
	}
	if err := handler.Handle(context.Background(), *job); err != nil {
		t.Fatalf("render public film: %v", err)
	}
	row, _ = store.GetWrappedPublicVideo(2026, learner.ID, 1)
	if row == nil || row.Status != storage.WrappedVideoStatusReady {
		t.Fatalf("public row not ready: %+v", row)
	}

	publicTokenPath := "/api/wrapped/share/" + shareOut.Token
	pubRec := doJSONReq(t, mux, http.MethodGet, publicTokenPath, "", nil)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("public share GET = %d: %s", pubRec.Code, pubRec.Body.String())
	}
	var pubOut struct {
		Video *wrapped.PublicShareVideoState `json:"video"`
	}
	_ = json.Unmarshal(pubRec.Body.Bytes(), &pubOut)
	if pubOut.Video == nil || pubOut.Video.Status != storage.WrappedVideoStatusReady || !pubOut.Video.CanPlay || !pubOut.Video.CanDownload || pubOut.Video.FilmURL == "" {
		t.Fatalf("unexpected public video state: %+v", pubOut.Video)
	}
	filmRec := doJSONReq(t, mux, http.MethodGet, pubOut.Video.FilmURL, "", nil)
	if filmRec.Code != http.StatusOK || filmRec.Body.String() != "public-film-bytes" {
		t.Fatalf("public film GET = %d body=%q", filmRec.Code, filmRec.Body.String())
	}
	if ct := filmRec.Header().Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("public film content type = %q", ct)
	}
	downloadRec := doJSONReq(t, mux, http.MethodGet, pubOut.Video.DownloadURL, "", nil)
	if downloadRec.Code != http.StatusOK || !strings.HasPrefix(downloadRec.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("public download = %d disposition=%q", downloadRec.Code, downloadRec.Header().Get("Content-Disposition"))
	}
	posterRec := doJSONReq(t, mux, http.MethodGet, pubOut.Video.PosterURL, "", nil)
	if posterRec.Code != http.StatusOK || posterRec.Body.String() != "public-poster-bytes" || posterRec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("public poster = %d ct=%q body=%q", posterRec.Code, posterRec.Header().Get("Content-Type"), posterRec.Body.String())
	}

	// Section change invalidates the old fingerprint and requires a new render.
	rec = doJSONReq(t, mux, http.MethodPost, "/api/wrapped/share", learnerTok, map[string]any{
		"year": 2026, "enabled": true, "approved_sections": []string{"headline"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("update share sections = %d: %s", rec.Code, rec.Body.String())
	}
	newRow, _ := store.GetWrappedPublicVideo(2026, learner.ID, 1)
	if newRow == nil || newRow.Status != storage.WrappedVideoStatusQueued || newRow.ShareFingerprint == row.ShareFingerprint {
		t.Fatalf("section change did not queue a new fingerprint: old=%+v new=%+v", row, newRow)
	}
	if oldFilm := doJSONReq(t, mux, http.MethodGet, pubOut.Video.FilmURL, "", nil); oldFilm.Code != http.StatusNotFound {
		t.Fatalf("stale public film after section change = %d, want 404", oldFilm.Code)
	}

	// Revocation immediately invalidates JSON and artifact URLs.
	rec = doJSONReq(t, mux, http.MethodPost, "/api/wrapped/share", learnerTok, map[string]any{"year": 2026, "enabled": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("disable share = %d: %s", rec.Code, rec.Body.String())
	}
	if got := doJSONReq(t, mux, http.MethodGet, publicTokenPath, "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("revoked share JSON = %d, want 404", got.Code)
	}
	if got := doJSONReq(t, mux, http.MethodGet, pubOut.Video.FilmURL, "", nil); got.Code != http.StatusNotFound {
		t.Fatalf("revoked film URL = %d, want 404", got.Code)
	}
}

func TestPublicShareFilmHiddenPrivacyInvalidatesCachedRender(t *testing.T) {
	srv, mux, store, authSvc := setupWrappedTestServer(t)
	artifacts, err := blobs.NewLocalStore(t.TempDir(), blobs.Limits{MaxSize: 64 << 20})
	if err != nil {
		t.Fatalf("NewLocalStore: %v", err)
	}
	srv.wrappedArtifacts = artifacts
	srv.jobQueue = store.Jobs()
	srv.jobsEnabled = true
	learnerTok, learner, err := authSvc.Signup("Grace Hopper", "grace_public", "Password123!")
	if err != nil {
		t.Fatalf("Signup: %v", err)
	}
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if _, err := store.UpsertWrappedCampaign(storage.WrappedCampaign{
		Year: 2026, Status: wrapped.CampaignStatusPublished, CalculationVersion: wrapped.CalculationVersion,
		WindowStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), WindowEnd: now,
		FrozenAt: now, PublishedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("UpsertWrappedCampaign: %v", err)
	}
	raw := filmBatchTestPayload("Grace Hopper", "grace_public", wrapped.EligibilityFull, 8)
	if _, err := store.SaveWrappedSnapshot(storage.WrappedSnapshot{
		Year: 2026, StudentID: learner.ID, CalculationVersion: wrapped.CalculationVersion,
		Eligibility: wrapped.EligibilityFull, PayloadJSON: raw, ComputedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("SaveWrappedSnapshot: %v", err)
	}
	rec := doJSONReq(t, mux, http.MethodPost, "/api/wrapped/share", learnerTok, map[string]any{
		"year": 2026, "enabled": true, "approved_sections": []string{"headline"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("enable share = %d: %s", rec.Code, rec.Body.String())
	}
	var shareOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &shareOut)
	job, _ := store.Jobs().Claim(context.Background(), "public-privacy-worker", time.Now().UTC().Add(time.Minute), time.Minute)
	if job == nil {
		t.Fatal("expected queued public job")
	}
	handler := &wrappedfilm.Handler{
		Store: store.Wrapped(), Renderer: staticFilmRenderer{result: &wrappedfilm.Result{Film: []byte("film"), Poster: []byte("poster"), DurationMS: 1000, Width: 1080, Height: 1920}},
		Artifacts: artifacts, FilmVersion: wrapped.FilmVersion, Now: time.Now,
		Privacy: func(studentID string) (string, error) {
			raw, err := store.GetSettings(studentID)
			if err != nil {
				return "", err
			}
			return leaderboard.Privacy(raw), nil
		},
	}
	if err := handler.Handle(context.Background(), *job); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	publicPath := "/api/wrapped/share/" + shareOut.Token
	before := doJSONReq(t, mux, http.MethodGet, publicPath, "", nil)
	var beforeOut struct {
		Video *wrapped.PublicShareVideoState `json:"video"`
	}
	_ = json.Unmarshal(before.Body.Bytes(), &beforeOut)
	if beforeOut.Video == nil || !beforeOut.Video.CanPlay {
		t.Fatalf("expected playable public video before privacy change: %s", before.Body.String())
	}
	if err := store.UpdateSettings(learner.ID, `{"leaderboard_privacy":"hidden"}`); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	after := doJSONReq(t, mux, http.MethodGet, publicPath, "", nil)
	if after.Code != http.StatusOK {
		t.Fatalf("public JSON after privacy change = %d", after.Code)
	}
	var afterOut struct {
		Video *wrapped.PublicShareVideoState `json:"video"`
	}
	_ = json.Unmarshal(after.Body.Bytes(), &afterOut)
	if afterOut.Video == nil || afterOut.Video.CanPlay || afterOut.Video.Status != "none" {
		t.Fatalf("hidden privacy must invalidate cached public video: %+v", afterOut.Video)
	}
	if film := doJSONReq(t, mux, http.MethodGet, beforeOut.Video.FilmURL, "", nil); film.Code != http.StatusNotFound {
		t.Fatalf("cached public film after privacy change = %d, want 404", film.Code)
	}
}
