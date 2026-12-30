package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chuma-beep/mathua/internal/storage"
)

func uploadCourseMapperPreview(t *testing.T, mux *http.ServeMux, token string, data []byte, idempotencyKey string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("document", "syllabus.docx")
	if err != nil {
		t.Fatalf("multipart: %v", err)
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/course-mapper/import/preview", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func commitCourseMapperPreview(t *testing.T, mux *http.ServeMux, token string, body any, headerKey string) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/course-mapper/import/commit", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if headerKey != "" {
		req.Header.Set("Idempotency-Key", headerKey)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

type coursePreviewEnvelope struct {
	Preview struct {
		ID             string `json:"id"`
		Kind           string `json:"kind"`
		Status         string `json:"status"`
		Checksum       string `json:"checksum"`
		IdempotencyKey string `json:"idempotency_key"`
		Issues         []struct {
			Code     string `json:"code"`
			Message  string `json:"message"`
			Blocking bool   `json:"blocking"`
		} `json:"issues"`
		Document struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"document"`
		Map struct {
			ID         string `json:"id"`
			DocumentID string `json:"document_id"`
			Status     string `json:"status"`
		} `json:"map"`
	} `json:"preview"`
}

type courseCommitEnvelope struct {
	ReceiptID string `json:"receipt_id"`
	PreviewID string `json:"preview_id"`
	Document  struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		ExtractedJSON string `json:"-"`
	} `json:"document"`
	Map struct {
		ID         string `json:"id"`
		DocumentID string `json:"document_id"`
		Status     string `json:"status"`
		Topics     []struct {
			Name string `json:"name"`
		} `json:"topics"`
	} `json:"map"`
}

func TestCourseMapperUploadPreviewAndIdempotentCommit(t *testing.T) {
	_, mux, repo, token, studentID := courseMapperServer(t)
	seedPremium(t, repo, studentID)
	sqlite, ok := repo.(*storage.SQLiteStore)
	if !ok {
		t.Fatalf("store is %T", repo)
	}
	data := courseMapperDocx(t)
	preview := uploadCourseMapperPreview(t, mux, token, data, "preview-key-1")
	if preview.Code != http.StatusCreated {
		t.Fatalf("preview = %d %s", preview.Code, preview.Body.String())
	}
	var got coursePreviewEnvelope
	if err := json.Unmarshal(preview.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Preview.ID == "" || got.Preview.Status != "ready" || got.Preview.Kind != "course_upload" || len(got.Preview.Checksum) != 64 {
		t.Fatalf("unexpected preview: %+v", got.Preview)
	}
	if got.Preview.Document.ID == "" || got.Preview.Map.ID == "" {
		t.Fatalf("preview did not compute a candidate map: %+v", got.Preview)
	}
	docs, err := sqlite.CourseMapper().ListCourseDocuments(studentID)
	if err != nil || len(docs) != 0 {
		t.Fatalf("preview created visible documents: %+v err=%v", docs, err)
	}
	maps, err := sqlite.CourseMapper().ListCourseMaps(studentID)
	if err != nil || len(maps) != 0 {
		t.Fatalf("preview created visible maps: %+v err=%v", maps, err)
	}

	replay := uploadCourseMapperPreview(t, mux, token, data, "preview-key-1")
	if replay.Code != http.StatusOK {
		t.Fatalf("preview replay = %d %s", replay.Code, replay.Body.String())
	}
	var replayed coursePreviewEnvelope
	if err := json.Unmarshal(replay.Body.Bytes(), &replayed); err != nil {
		t.Fatal(err)
	}
	if replayed.Preview.ID != got.Preview.ID || replayed.Preview.IdempotencyKey != "preview-key-1" {
		t.Fatalf("preview replay changed identity: %+v", replayed.Preview)
	}
	conflict := uploadCourseMapperPreview(t, mux, token, append(append([]byte{}, data...), 'x'), "preview-key-1")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("preview key conflict = %d %s", conflict.Code, conflict.Body.String())
	}

	commit := commitCourseMapperPreview(t, mux, token, map[string]any{
		"preview_id":      got.Preview.ID,
		"idempotency_key": "commit-key-1",
	}, "")
	if commit.Code != http.StatusCreated {
		t.Fatalf("commit = %d %s", commit.Code, commit.Body.String())
	}
	var receipt courseCommitEnvelope
	if err := json.Unmarshal(commit.Body.Bytes(), &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.ReceiptID == "" || receipt.PreviewID != got.Preview.ID || receipt.Document.ID != got.Preview.Document.ID || receipt.Map.ID != got.Preview.Map.ID || receipt.Map.Status != "draft" || len(receipt.Map.Topics) == 0 {
		t.Fatalf("unexpected commit response: %+v", receipt)
	}
	storedDoc, err := sqlite.CourseMapper().GetCourseDocument(studentID, receipt.Document.ID, true)
	if err != nil || storedDoc == nil || len(storedDoc.Original) != len(data) {
		t.Fatalf("stored document: %+v err=%v", storedDoc, err)
	}
	storedMap, storedTopics, err := sqlite.CourseMapper().GetCourseMap(studentID, receipt.Map.ID)
	if err != nil || storedMap == nil || len(storedTopics) == 0 {
		t.Fatalf("stored map: %+v topics=%d err=%v", storedMap, len(storedTopics), err)
	}

	retry := commitCourseMapperPreview(t, mux, token, map[string]any{
		"preview_id":      got.Preview.ID,
		"idempotency_key": "commit-key-1",
	}, "")
	if retry.Code != http.StatusOK {
		t.Fatalf("commit retry = %d %s", retry.Code, retry.Body.String())
	}
	var retried courseCommitEnvelope
	if err := json.Unmarshal(retry.Body.Bytes(), &retried); err != nil {
		t.Fatal(err)
	}
	if retried.ReceiptID != receipt.ReceiptID || retried.Map.ID != receipt.Map.ID {
		t.Fatalf("retry returned a different receipt: %+v vs %+v", retried, receipt)
	}
	if docs, _ := sqlite.CourseMapper().ListCourseDocuments(studentID); len(docs) != 1 {
		t.Fatalf("retry created a duplicate document: %d", len(docs))
	}
	secondKey := commitCourseMapperPreview(t, mux, token, map[string]any{
		"preview_id":      got.Preview.ID,
		"idempotency_key": "commit-key-2",
	}, "")
	if secondKey.Code != http.StatusConflict {
		t.Fatalf("second commit key = %d %s", secondKey.Code, secondKey.Body.String())
	}
}

func TestCourseMapperPreviewInvalidUploadBlocksCommit(t *testing.T) {
	_, mux, repo, token, studentID := courseMapperServer(t)
	seedPremium(t, repo, studentID)
	preview := uploadCourseMapperPreview(t, mux, token, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00}, "")
	if preview.Code != http.StatusCreated {
		t.Fatalf("invalid preview = %d %s", preview.Code, preview.Body.String())
	}
	var got coursePreviewEnvelope
	if err := json.Unmarshal(preview.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Preview.Status != "invalid" || len(got.Preview.Issues) == 0 || !got.Preview.Issues[0].Blocking {
		t.Fatalf("invalid preview was not blocked: %+v", got.Preview)
	}
	commit := commitCourseMapperPreview(t, mux, token, map[string]any{
		"preview_id":      got.Preview.ID,
		"idempotency_key": "commit-invalid",
	}, "")
	if commit.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid commit = %d %s", commit.Code, commit.Body.String())
	}
	if docs, _ := repo.(*storage.SQLiteStore).CourseMapper().ListCourseDocuments(studentID); len(docs) != 0 {
		t.Fatalf("invalid preview visible documents = %d", len(docs))
	}
}

func TestCourseMapperLibraryImportPreviewAndCommit(t *testing.T) {
	t.Setenv("FRONTEND_URL", "")
	mux, store, drive, _ := newIntegrationTestServer(t)
	alice, aliceID := integrationGuest(t, mux, store)
	connectFakeDrive(t, mux, alice)
	drive.downloadBody = "# Week 1\n\nLimits and continuity.\n\n# Week 2\n\nDerivatives.\n"
	drive.downloadType = "text/markdown"
	imported := integrationRequest(t, mux, http.MethodPost, "/api/integrations/fake/import", alice, `{"file_id":"drive-file-1","name":"syllabus.md"}`)
	if imported.Code != http.StatusCreated {
		t.Fatalf("import document = %d %s", imported.Code, imported.Body.String())
	}
	var document documentResponse
	if err := json.Unmarshal(imported.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	extract := integrationRequest(t, mux, http.MethodPost, "/api/documents/"+document.ID+"/extract", alice, "")
	if extract.Code != http.StatusCreated {
		t.Fatalf("extract = %d %s", extract.Code, extract.Body.String())
	}
	preview := integrationRequest(t, mux, http.MethodPost, "/api/course-mapper/import/preview", alice, `{"document_id":"`+document.ID+`"}`)
	if preview.Code != http.StatusCreated {
		t.Fatalf("library preview = %d %s", preview.Code, preview.Body.String())
	}
	var got coursePreviewEnvelope
	if err := json.Unmarshal(preview.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Preview.Kind != "course_library" || got.Preview.Status != "ready" || got.Preview.Map.ID == "" {
		t.Fatalf("unexpected library preview: %+v", got.Preview)
	}
	commit := commitCourseMapperPreview(t, mux, alice, map[string]any{
		"preview_id":      got.Preview.ID,
		"idempotency_key": "library-commit-1",
	}, "")
	if commit.Code != http.StatusCreated {
		t.Fatalf("library commit = %d %s", commit.Code, commit.Body.String())
	}
	var receipt courseCommitEnvelope
	if err := json.Unmarshal(commit.Body.Bytes(), &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Document.ID != document.ID || receipt.Map.DocumentID != document.ID || len(receipt.Map.Topics) != 2 {
		t.Fatalf("unexpected library commit: %+v", receipt)
	}
	replay := commitCourseMapperPreview(t, mux, alice, map[string]any{
		"preview_id":      got.Preview.ID,
		"idempotency_key": "library-commit-1",
	}, "")
	if replay.Code != http.StatusOK {
		t.Fatalf("library commit replay = %d %s", replay.Code, replay.Body.String())
	}
	// A second preview for the same library file sees the existing map.
	again := integrationRequest(t, mux, http.MethodPost, "/api/course-mapper/import/preview", alice, `{"document_id":"`+document.ID+`"}`)
	if again.Code != http.StatusConflict {
		t.Fatalf("second library preview = %d %s", again.Code, again.Body.String())
	}
	_ = aliceID
}
