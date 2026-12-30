package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/chuma-beep/mathua/internal/playbooks"
)

type playbookTestStore interface {
	CreateStudent(name string) (*Student, error)
	DeleteAccount(studentID string) error
	Playbooks() PlaybookStore
}

func runPlaybookStorageLifecycle(t *testing.T, store playbookTestStore) {
	t.Helper()
	ctx := context.Background()
	owner, err := store.CreateStudent("Playbook Owner")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.CreateStudent("Playbook Other")
	if err != nil {
		t.Fatal(err)
	}
	ps := store.Playbooks()
	now := time.Now().UTC().Add(time.Minute)
	record := playbooks.Playbook{
		StudentID:       owner.ID,
		WorkspaceID:     "ws-1",
		Slug:            "essay-coach",
		Name:            "Essay Coach",
		Description:     "Give concise feedback.",
		Version:         "1.0.0",
		Instructions:    "Review the thesis first.",
		ReferencesJSON:  `[{"path":"references/rubric.md","content":"Claim, evidence, reasoning."}]`,
		FrontmatterJSON: `{"name":"Essay Coach","description":"Give concise feedback.","version":"1.0.0","slug":"essay-coach"}`,
		SourceFilename:  "essay.zip",
		Checksum:        "checksum-1",
		IdempotencyKey:  "import-1",
		ProvenanceJSON:  `{"source_filename":"essay.zip","checksum":"checksum-1"}`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	created, isNew, err := ps.CreatePlaybook(ctx, record, now)
	if err != nil || !isNew || created.ID == "" {
		t.Fatalf("CreatePlaybook: %+v new=%v err=%v", created, isNew, err)
	}
	replayed, isNew, err := ps.CreatePlaybook(ctx, record, now)
	if err != nil || isNew || replayed.ID != created.ID {
		t.Fatalf("idempotent replay: %+v new=%v err=%v", replayed, isNew, err)
	}
	conflict := record
	conflict.Checksum = "checksum-other"
	if _, _, err := ps.CreatePlaybook(ctx, conflict, now); !errors.Is(err, playbooks.ErrConflict) {
		t.Fatalf("checksum conflict err=%v", err)
	}
	duplicateSlug := record
	duplicateSlug.IdempotencyKey = "import-2"
	duplicateSlug.Checksum = "checksum-2"
	if _, _, err := ps.CreatePlaybook(ctx, duplicateSlug, now); !errors.Is(err, playbooks.ErrConflict) {
		t.Fatalf("slug conflict err=%v", err)
	}
	got, err := ps.GetPlaybook(ctx, owner.ID, created.ID)
	if err != nil || got == nil || got.Instructions != record.Instructions || got.WorkspaceID != "ws-1" {
		t.Fatalf("GetPlaybook: %+v err=%v", got, err)
	}
	if foreign, err := ps.GetPlaybook(ctx, other.ID, created.ID); err != nil || foreign != nil {
		t.Fatalf("foreign get: %+v err=%v", foreign, err)
	}
	list, err := ps.ListPlaybooks(ctx, owner.ID, "ws-1")
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list: %+v err=%v", list, err)
	}
	if list, err := ps.ListPlaybooks(ctx, owner.ID, "ws-2"); err != nil || len(list) != 0 {
		t.Fatalf("workspace filter: %+v err=%v", list, err)
	}
	if list, err := ps.ListPlaybooks(ctx, other.ID, ""); err != nil || len(list) != 0 {
		t.Fatalf("other list: %+v err=%v", list, err)
	}
	if deleted, err := ps.DeletePlaybook(ctx, other.ID, created.ID); err != nil || deleted {
		t.Fatalf("foreign delete=%v err=%v", deleted, err)
	}
	if deleted, err := ps.DeletePlaybook(ctx, owner.ID, created.ID); err != nil || !deleted {
		t.Fatalf("delete=%v err=%v", deleted, err)
	}
	if got, err := ps.GetPlaybook(ctx, owner.ID, created.ID); err != nil || got != nil {
		t.Fatalf("get after delete: %+v err=%v", got, err)
	}
	// Account deletion removes imported playbooks through the foreign key.
	cascade, isNew, err := ps.CreatePlaybook(ctx, record, now)
	if err != nil || !isNew {
		t.Fatalf("create before cascade: %+v new=%v err=%v", cascade, isNew, err)
	}
	if err := store.DeleteAccount(owner.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := ps.GetPlaybook(ctx, owner.ID, cascade.ID); err != nil || got != nil {
		t.Fatalf("cascade left playbook: %+v err=%v", got, err)
	}
}

func TestPlaybookStorageSQLite(t *testing.T) {
	runPlaybookStorageLifecycle(t, newSQLiteStore(t))
}

func TestPlaybookStoragePostgresParity(t *testing.T) {
	runPlaybookStorageLifecycle(t, newPostgresStore(t))
}
