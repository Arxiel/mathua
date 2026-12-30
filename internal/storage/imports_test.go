package storage

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/chuma-beep/mathua/internal/imports"
)

type importTestStore interface {
	CreateStudent(name string) (*Student, error)
	DeleteAccount(studentID string) error
	Imports() ImportStore
	CourseMapper() CourseMapperStore
}

func importTestPayload(studentID, docID, mapID, checksum string, topicNames ...string) imports.CourseCommitPayload {
	now := time.Now().UTC()
	topics := make([]imports.CourseTopic, 0, len(topicNames))
	for i, name := range topicNames {
		topics = append(topics, imports.CourseTopic{
			ID:           mapID + "-t" + string(rune('a'+i)),
			MapID:        mapID,
			Ordinal:      i,
			OriginalName: name,
			Name:         name,
			Confidence:   "high",
			Status:       "suggested",
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	return imports.CourseCommitPayload{
		Mode: imports.KindCourseUpload,
		Document: imports.CourseDocument{
			ID:            docID,
			StudentID:     studentID,
			Filename:      "syllabus.md",
			ContentType:   "text/markdown",
			SizeBytes:     12,
			SHA256:        checksum,
			PageCount:     1,
			Status:        "extracted",
			ExtractedJSON: `{"page_count":1}`,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		Map: imports.CourseMap{
			ID:           mapID,
			StudentID:    studentID,
			DocumentID:   docID,
			MetaJSON:     `{"Title":{"Value":"Calculus","Status":"explicit"},"DailyMinutes":30}`,
			DailyMinutes: 30,
			Status:       "draft",
			CreatedAt:    now,
			UpdatedAt:    now,
		},
		Topics: topics,
	}
}

func runImportLifecycle(t *testing.T, store importTestStore) {
	t.Helper()
	student, err := store.CreateStudent("Import Learner")
	if err != nil {
		t.Fatalf("CreateStudent: %v", err)
	}
	other, err := store.CreateStudent("Other Importer")
	if err != nil {
		t.Fatalf("CreateStudent other: %v", err)
	}
	is := store.Imports()
	now := time.Now().UTC().Add(time.Minute)
	source := []byte("# Week 1\nLimits\n")
	checksum := imports.Checksum(source)
	payload := importTestPayload(student.ID, "doc-1", "map-1", checksum, "Limits", "Derivatives")
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	preview := imports.Preview{
		StudentID:      student.ID,
		Kind:           imports.KindCourseUpload,
		Scope:          "course_mapper",
		IdempotencyKey: "preview-1",
		Checksum:       checksum,
		Status:         imports.StatusReady,
		PayloadJSON:    string(payloadJSON),
		IssuesJSON:     `[{"code":"warning","message":"check topics"}]`,
		Source:         source,
		ExpiresAt:      now.Add(imports.DefaultPreviewTTL),
		CreatedAt:      now,
	}
	created, isNew, err := is.CreateImportPreview(preview)
	if err != nil || !isNew || created.ID == "" {
		t.Fatalf("CreateImportPreview: %+v new=%v err=%v", created, isNew, err)
	}
	replayed, isNew, err := is.CreateImportPreview(preview)
	if err != nil || isNew || replayed.ID != created.ID {
		t.Fatalf("idempotent preview: %+v new=%v err=%v", replayed, isNew, err)
	}
	conflicting := preview
	conflicting.Checksum = imports.Checksum([]byte("different"))
	if _, _, err := is.CreateImportPreview(conflicting); !errors.Is(err, imports.ErrConflict) {
		t.Fatalf("preview checksum conflict err=%v", err)
	}
	if got, err := is.GetImportPreview(student.ID, created.ID); err != nil || got == nil || string(got.Source) != string(source) {
		t.Fatalf("GetImportPreview: %+v err=%v", got, err)
	}
	if got, err := is.GetImportPreview(other.ID, created.ID); err != nil || got != nil {
		t.Fatalf("foreign preview: %+v err=%v", got, err)
	}
	if _, _, err := is.CommitCourseImport(other.ID, created.ID, "steal", now); !errors.Is(err, imports.ErrNotFound) {
		t.Fatalf("foreign commit err=%v", err)
	}
	if _, _, err := is.CommitCourseImport(student.ID, created.ID, "  ", now); !errors.Is(err, imports.ErrInvalid) {
		t.Fatalf("blank key commit err=%v", err)
	}
	expired := preview
	expired.IdempotencyKey = "preview-expired"
	expired.ExpiresAt = now.Add(-time.Hour)
	expired.CreatedAt = now.Add(-2 * time.Hour)
	expiredPreview, isNew, err := is.CreateImportPreview(expired)
	if err != nil || !isNew {
		t.Fatalf("expired preview create: %+v new=%v err=%v", expiredPreview, isNew, err)
	}
	if _, _, err := is.CommitCourseImport(student.ID, expiredPreview.ID, "expired-key", now); !errors.Is(err, imports.ErrExpired) {
		t.Fatalf("expired commit err=%v", err)
	}

	// A commit that fails while inserting topics must leave no visible rows.
	badPayload := payload
	badPayload.Topics = []imports.CourseTopic{payload.Topics[0], payload.Topics[0]}
	badJSON, _ := json.Marshal(badPayload)
	badPreview := preview
	badPreview.IdempotencyKey = "preview-bad"
	badPreview.PayloadJSON = string(badJSON)
	badCreated, _, err := is.CreateImportPreview(badPreview)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := is.CommitCourseImport(student.ID, badCreated.ID, "bad-key", now); err == nil {
		t.Fatal("duplicate topic commit succeeded")
	}
	if doc, err := store.CourseMapper().GetCourseDocument(student.ID, "doc-1", true); err != nil || doc != nil {
		t.Fatalf("failed commit left a document: %+v err=%v", doc, err)
	}
	if m, topics, err := store.CourseMapper().GetCourseMap(student.ID, "map-1"); err != nil || m != nil || len(topics) != 0 {
		t.Fatalf("failed commit left a map: %+v topics=%d err=%v", m, len(topics), err)
	}

	commit, createdCommit, err := is.CommitCourseImport(student.ID, created.ID, "commit-1", now)
	if err != nil || !createdCommit || commit.ID == "" || commit.ResultJSON == "" {
		t.Fatalf("CommitCourseImport: %+v created=%v err=%v", commit, createdCommit, err)
	}
	var result imports.CourseCommitResult
	if err := json.Unmarshal([]byte(commit.ResultJSON), &result); err != nil || result.PreviewID != created.ID || result.Document.ID != "doc-1" || len(result.Topics) != 2 {
		t.Fatalf("receipt result: %+v err=%v", result, err)
	}
	doc, err := store.CourseMapper().GetCourseDocument(student.ID, "doc-1", true)
	if err != nil || doc == nil || string(doc.Original) != string(source) || doc.Status != "extracted" {
		t.Fatalf("committed document: %+v err=%v", doc, err)
	}
	m, topics, err := store.CourseMapper().GetCourseMap(student.ID, "map-1")
	if err != nil || m == nil || len(topics) != 2 || topics[0].Name != "Limits" {
		t.Fatalf("committed map: %+v topics=%+v err=%v", m, topics, err)
	}
	again, createdCommit, err := is.CommitCourseImport(student.ID, created.ID, "commit-1", now.Add(time.Hour))
	if err != nil || createdCommit || again.ID != commit.ID {
		t.Fatalf("idempotent commit: %+v created=%v err=%v", again, createdCommit, err)
	}
	if got, err := is.GetImportCommitByKey(student.ID, imports.KindCourseUpload, "commit-1"); err != nil || got == nil || got.ID != commit.ID {
		t.Fatalf("GetImportCommitByKey: %+v err=%v", got, err)
	}
	if _, _, err := is.CommitCourseImport(student.ID, created.ID, "commit-2", now); !errors.Is(err, imports.ErrAlreadyCommit) {
		t.Fatalf("second key commit err=%v", err)
	}
	// Same key against another preview conflicts.
	otherPayload := importTestPayload(student.ID, "doc-2", "map-2", checksum, "Series")
	otherJSON, _ := json.Marshal(otherPayload)
	otherPreview := preview
	otherPreview.IdempotencyKey = "preview-2"
	otherPreview.PayloadJSON = string(otherJSON)
	otherCreated, _, err := is.CreateImportPreview(otherPreview)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := is.CommitCourseImport(student.ID, otherCreated.ID, "commit-1", now); !errors.Is(err, imports.ErrConflict) {
		t.Fatalf("key reuse across previews err=%v", err)
	}
	if got, err := is.GetImportPreview(student.ID, created.ID); err != nil || got == nil || got.Status != imports.StatusCommitted {
		t.Fatalf("preview after commit: %+v err=%v", got, err)
	}
	deleted, err := is.DeleteExpiredImportPreviews(now.Add(imports.DefaultPreviewTTL * 2))
	if err != nil || deleted < 1 {
		t.Fatalf("DeleteExpiredImportPreviews deleted=%d err=%v", deleted, err)
	}
	if got, _ := is.GetImportPreview(student.ID, expiredPreview.ID); got != nil {
		t.Fatalf("expired preview survived cleanup: %+v", got)
	}
	if got, _ := is.GetImportPreview(student.ID, created.ID); got == nil {
		t.Fatal("committed preview was deleted by expiry cleanup")
	}
	if err := store.DeleteAccount(student.ID); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if got, _ := is.GetImportPreview(student.ID, created.ID); got != nil {
		t.Fatalf("account delete left preview: %+v", got)
	}
}

func TestImportsSQLite(t *testing.T) {
	runImportLifecycle(t, newSQLiteStore(t))
}

func TestImportsPostgresParity(t *testing.T) {
	runImportLifecycle(t, newPostgresStore(t))
}
