package playbooks

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	return makeZipWithMode(t, files, nil)
}

func makeZipWithMode(t *testing.T, files map[string]string, modes map[string]os.FileMode) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if modes != nil {
			if mode, ok := modes[name]; ok {
				header.SetMode(mode)
			}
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

func TestImportRawSkillStripsAlwaysOnAndParsesMultiline(t *testing.T) {
	raw := "---\n" +
		"name: \"Socratic Tutor\"\n" +
		"description: >\n  Ask one focused question\n  at a time.\n" +
		"always-on: true\n" +
		"activation: always\n" +
		"allowed-tools: read\n" +
		"---\n\n# Socratic Tutor\n\nAsk a question before giving a hint.\n"
	parsed, err := Import("skill.md", []byte(raw), time.Date(2026, 12, 30, 1, 2, 3, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Slug != "socratic-tutor" || parsed.Name != "Socratic Tutor" {
		t.Fatalf("unexpected metadata: %+v", parsed)
	}
	if parsed.Description != "Ask one focused question at a time." {
		t.Fatalf("description = %q", parsed.Description)
	}
	if len(parsed.Provenance.StrippedFlags) != 2 {
		t.Fatalf("stripped flags = %v", parsed.Provenance.StrippedFlags)
	}
	if strings.Contains(parsed.FrontmatterJSON, "always") {
		t.Fatalf("frontmatter kept always-on flag: %s", parsed.FrontmatterJSON)
	}
	if len(parsed.Provenance.IgnoredFrontmatter) != 1 || parsed.Provenance.IgnoredFrontmatter[0] != "allowed-tools" {
		t.Fatalf("ignored frontmatter = %v", parsed.Provenance.IgnoredFrontmatter)
	}
	if parsed.Checksum != Checksum([]byte(raw)) {
		t.Fatalf("checksum mismatch")
	}
}

func TestImportZipKeepsReferencesAndStripsExecutableMode(t *testing.T) {
	files := map[string]string{
		"my-skill/SKILL.md":             "---\nname: Essay Coach\ndescription: Give concise feedback.\n---\n\nReview the thesis first.\n",
		"my-skill/references/rubric.md": "Claim, evidence, reasoning.\n",
		"my-skill/notes.txt":            "Short note.\n",
	}
	modes := map[string]os.FileMode{"my-skill/references/rubric.md": 0755 | os.ModeDir&0}
	data := makeZipWithMode(t, files, modes)
	parsed, err := Import("essay.zip", data, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Slug != "essay-coach" || len(parsed.References) != 2 {
		t.Fatalf("unexpected parsed: %+v", parsed)
	}
	if parsed.References[0].Path != "notes.txt" || parsed.References[1].Path != "references/rubric.md" {
		t.Fatalf("references = %+v", parsed.References)
	}
	if len(parsed.Provenance.StrippedExecutables) != 1 || parsed.Provenance.StrippedExecutables[0] != "my-skill/references/rubric.md" {
		t.Fatalf("stripped executables = %v", parsed.Provenance.StrippedExecutables)
	}
	if parsed.Provenance.ArchiveBytes != len(data) || parsed.Provenance.EntryCount != 3 {
		t.Fatalf("provenance = %+v", parsed.Provenance)
	}
}

func TestImportRejectsArchiveHazards(t *testing.T) {
	valid := "---\nname: Safe\ndescription: Safe skill.\n---\n\nBody.\n"
	cases := []struct {
		name    string
		files   map[string]string
		modes   map[string]os.FileMode
		wantErr error
	}{
		{
			name: "path traversal",
			files: map[string]string{
				"../evil.md": valid,
				"SKILL.md":   valid,
			},
			wantErr: ErrInvalidArchive,
		},
		{
			name: "symlink",
			files: map[string]string{
				"SKILL.md": valid,
			},
			modes:   map[string]os.FileMode{"SKILL.md": os.ModeSymlink | 0777},
			wantErr: ErrSymlink,
		},
		{
			name: "executable script",
			files: map[string]string{
				"SKILL.md": valid,
				"run.sh":   "echo hi\n",
			},
			wantErr: ErrUnsupportedEntry,
		},
		{
			name: "missing skill",
			files: map[string]string{
				"README.md": "No skill here.\n",
			},
			wantErr: ErrMissingSkill,
		},
		{
			name: "reference outside root",
			files: map[string]string{
				"skill/SKILL.md": valid,
				"other/ref.md":   "outside\n",
			},
			wantErr: ErrInvalidArchive,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := makeZipWithMode(t, tc.files, tc.modes)
			_, err := Import("bad.zip", data, time.Now())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestImportRejectsZipBomb(t *testing.T) {
	files := map[string]string{
		"SKILL.md":          "---\nname: Big\ndescription: Big ref.\n---\n\nBody.\n",
		"references/big.md": strings.Repeat("a", 300<<10),
	}
	data := makeZip(t, files)
	_, err := Import("bomb.zip", data, time.Now())
	if !errors.Is(err, ErrArchiveBomb) && !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want archive bomb or too large", err)
	}
}

func TestImportRejectsMalformedFrontmatter(t *testing.T) {
	cases := []string{
		"# no frontmatter\n",
		"---\nname: Only Name\n---\nBody\n",
		"---\nname: No Description\ndescription:\n---\nBody\n",
		"---\nname: Bad\nname: Duplicate\ndescription: x\n---\nBody\n",
		"---\nname: Bad\ndescription: x\nslug: ../escape\n---\nBody\n",
		"---\nname: Bad\ndescription: x\nalways-on: true\n---\n",
	}
	for _, raw := range cases {
		if _, err := Import("SKILL.md", []byte(raw), time.Now()); err == nil {
			t.Fatalf("accepted malformed skill: %q", raw)
		}
	}
	if _, err := Import("run.sh", []byte("echo hi"), time.Now()); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("raw script err = %v", err)
	}
}
