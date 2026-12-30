package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func playbookZip(t *testing.T, files map[string]string, modes map[string]os.FileMode) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if mode, ok := modes[name]; ok {
			header.SetMode(mode)
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadPlaybook(t *testing.T, mux *http.ServeMux, token, filename string, data []byte, idempotencyKey string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/playbooks", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func guestAuthToken(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	rec := postGuest(t, mux, `{}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("guest = %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Token == "" {
		t.Fatal("guest token missing")
	}
	return out.Token
}

func TestPlaybookImportStripsFlagsStoresProvenanceAndIsIdempotent(t *testing.T) {
	_, mux, _ := guestServer(t)
	token := guestAuthToken(t, mux)
	files := map[string]string{
		"essay/SKILL.md":             "---\nname: Essay Coach\ndescription: Give concise feedback.\nalways-on: true\nactivation: always\n---\n\nReview the thesis first.\n",
		"essay/references/rubric.md": "Claim, evidence, reasoning.\n",
	}
	data := playbookZip(t, files, map[string]os.FileMode{"essay/references/rubric.md": 0755})
	first := uploadPlaybook(t, mux, token, "essay.zip", data, "key-1")
	if first.Code != http.StatusCreated {
		t.Fatalf("first import = %d %s", first.Code, first.Body.String())
	}
	var out struct {
		Created  bool `json:"created"`
		Playbook struct {
			ID           string `json:"id"`
			Slug         string `json:"slug"`
			Instructions string `json:"instructions"`
			Checksum     string `json:"checksum"`
			References   []struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			} `json:"references"`
			Provenance struct {
				StrippedFlags       []string `json:"stripped_flags"`
				StrippedExecutables []string `json:"stripped_executables"`
			} `json:"provenance"`
		} `json:"playbook"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.Created || out.Playbook.ID == "" || out.Playbook.Slug != "essay-coach" {
		t.Fatalf("unexpected response: %+v", out)
	}
	if strings.Contains(first.Body.String(), `"always_on":true`) || strings.Contains(first.Body.String(), `"activation":`) || strings.Contains(first.Body.String(), `"always-on":true`) {
		t.Fatalf("always-on flag leaked as active frontmatter: %s", first.Body.String())
	}
	if len(out.Playbook.Provenance.StrippedFlags) != 2 || len(out.Playbook.Provenance.StrippedExecutables) != 1 {
		t.Fatalf("stripping not recorded: %+v", out.Playbook.Provenance)
	}
	if len(out.Playbook.References) != 1 || out.Playbook.References[0].Path != "references/rubric.md" {
		t.Fatalf("references = %+v", out.Playbook.References)
	}
	second := uploadPlaybook(t, mux, token, "essay.zip", data, "key-1")
	if second.Code != http.StatusOK {
		t.Fatalf("replay = %d %s", second.Code, second.Body.String())
	}
	var replay struct {
		Created  bool `json:"created"`
		Playbook struct {
			ID string `json:"id"`
		} `json:"playbook"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &replay); err != nil {
		t.Fatal(err)
	}
	if replay.Created || replay.Playbook.ID != out.Playbook.ID {
		t.Fatalf("replay did not return original: %+v", replay)
	}
	listReq := httptest.NewRequest(http.MethodGet, "/api/playbooks", nil)
	listReq.Header.Set("Authorization", "Bearer "+token)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"slug":"essay-coach"`) {
		t.Fatalf("list = %d %s", listRec.Code, listRec.Body.String())
	}
	otherToken := guestAuthToken(t, mux)
	foreign := httptest.NewRequest(http.MethodGet, "/api/playbooks/"+out.Playbook.ID, nil)
	foreign.Header.Set("Authorization", "Bearer "+otherToken)
	foreignRec := httptest.NewRecorder()
	mux.ServeHTTP(foreignRec, foreign)
	if foreignRec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner get = %d %s", foreignRec.Code, foreignRec.Body.String())
	}
}

func TestPlaybookImportRejectsHazardsAndBadRequests(t *testing.T) {
	_, mux, _ := guestServer(t)
	token := guestAuthToken(t, mux)
	valid := "---\nname: Safe\ndescription: Safe skill.\n---\n\nBody.\n"
	if rec := uploadPlaybook(t, mux, "", "SKILL.md", []byte(valid), "k"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no auth = %d", rec.Code)
	}
	if rec := uploadPlaybook(t, mux, token, "run.sh", []byte("echo hi"), "k"); rec.Code != http.StatusBadRequest {
		t.Fatalf("raw script = %d %s", rec.Code, rec.Body.String())
	}
	symlink := playbookZip(t, map[string]string{"SKILL.md": valid}, map[string]os.FileMode{"SKILL.md": os.ModeSymlink | 0777})
	if rec := uploadPlaybook(t, mux, token, "link.zip", symlink, "k-sym"); rec.Code != http.StatusBadRequest {
		t.Fatalf("symlink = %d %s", rec.Code, rec.Body.String())
	}
	traversal := playbookZip(t, map[string]string{"../evil.md": "x", "SKILL.md": valid}, nil)
	if rec := uploadPlaybook(t, mux, token, "trav.zip", traversal, "k-trav"); rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal = %d %s", rec.Code, rec.Body.String())
	}
	missing := playbookZip(t, map[string]string{"README.md": "no skill"}, nil)
	if rec := uploadPlaybook(t, mux, token, "missing.zip", missing, "k-miss"); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing skill = %d %s", rec.Code, rec.Body.String())
	}
	badFM := "---\nname: Only\n---\nBody\n"
	if rec := uploadPlaybook(t, mux, token, "SKILL.md", []byte(badFM), "k-fm"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad frontmatter = %d %s", rec.Code, rec.Body.String())
	}
	first := uploadPlaybook(t, mux, token, "SKILL.md", []byte(valid), "same-key")
	if first.Code != http.StatusCreated {
		t.Fatalf("first = %d %s", first.Code, first.Body.String())
	}
	changed := strings.Replace(valid, "Safe skill.", "Different skill.", 1)
	conflict := uploadPlaybook(t, mux, token, "SKILL.md", []byte(changed), "same-key")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("idempotency conflict = %d %s", conflict.Code, conflict.Body.String())
	}
}
