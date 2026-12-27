// Package wrappedfilm renders the versioned Wrapped film model into cached
// MP4 and poster artifacts. The renderer is deliberately an interface so the
// walking-skeleton worker can be tested without Bloodshot or ffmpeg and the
// backend can swap renderers later.
package wrappedfilm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chuma-beep/mathua/internal/wrapped"
)

const (
	// FilmVersion is the film template/contract version produced by this worker.
	FilmVersion = wrapped.FilmVersion

	DefaultFrames = 1067
	DefaultFPS    = 30
	DefaultWidth  = 1080
	DefaultHeight = 1920
	DefaultPoster = 55
)

// Result is the rendered film plus the metadata persisted with its artifact row.
type Result struct {
	Film       []byte
	Poster     []byte
	DurationMS int64
	Width      int
	Height     int
	Checksum   string
}

// Renderer turns a Wrapped film model into an MP4 and poster image.
type Renderer interface {
	Render(ctx context.Context, model wrapped.FilmModel) (*Result, error)
}

// CommandRenderer invokes the existing model-driven Python template, the
// pinned Bloodshot binary and ffmpeg in a per-job temporary directory.
type CommandRenderer struct {
	Python        string
	Script        string
	FontsDir      string
	AudioPath     string
	Bloodshot     string
	ProjectRender string
	LDPath        string
	FFmpeg        string
	WorkRoot      string
	Frames        int
	PosterFrame   int
	FPS           int
	Width         int
	Height        int
}

func (r *CommandRenderer) withDefaults() CommandRenderer {
	out := CommandRenderer{}
	if r != nil {
		out = *r
	}
	if out.Python == "" {
		out.Python = "/usr/bin/python3"
	}
	if out.Bloodshot == "" {
		out.Bloodshot = "bloodshot"
	}
	if out.FFmpeg == "" {
		out.FFmpeg = "ffmpeg"
	}
	if out.Frames <= 0 {
		out.Frames = DefaultFrames
	}
	if out.PosterFrame <= 0 {
		out.PosterFrame = DefaultPoster
	}
	if out.FPS <= 0 {
		out.FPS = DefaultFPS
	}
	if out.Width <= 0 {
		out.Width = DefaultWidth
	}
	if out.Height <= 0 {
		out.Height = DefaultHeight
	}
	return out
}

func (r *CommandRenderer) validate() error {
	if strings.TrimSpace(r.Script) == "" {
		return errors.New("wrappedfilm: render script is required")
	}
	if strings.TrimSpace(r.FontsDir) == "" {
		return errors.New("wrappedfilm: fonts directory is required")
	}
	if strings.TrimSpace(r.AudioPath) == "" {
		return errors.New("wrappedfilm: audio path is required")
	}
	for label, path := range map[string]string{
		"script": r.Script,
		"fonts":  r.FontsDir,
		"audio":  r.AudioPath,
	} {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("wrappedfilm: %s path %s: %w", label, path, err)
		}
	}
	return nil
}

// Render builds the Bloodshot project from the model JSON, renders the silent
// video, muxes the soundtrack, extracts the poster frame and returns the bytes.
func (r *CommandRenderer) Render(ctx context.Context, model wrapped.FilmModel) (*Result, error) {
	cfg := r.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	workDir, err := os.MkdirTemp(cfg.WorkRoot, "wrapped-film-*")
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: create workdir: %w", err)
	}
	defer os.RemoveAll(workDir)

	fontsAbs, err := filepath.Abs(cfg.FontsDir)
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: resolve fonts: %w", err)
	}
	if err := os.Symlink(fontsAbs, filepath.Join(workDir, "fonts")); err != nil {
		return nil, fmt.Errorf("wrappedfilm: link fonts: %w", err)
	}

	modelRaw, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: marshal model: %w", err)
	}
	modelPath := filepath.Join(workDir, "model.json")
	if err := os.WriteFile(modelPath, append(modelRaw, '\n'), 0o600); err != nil {
		return nil, fmt.Errorf("wrappedfilm: write model: %w", err)
	}
	projectPath := filepath.Join(workDir, "project.json")
	if _, err := runCommand(ctx, workDir, nil, cfg.Python, cfg.Script, "--model", modelPath, "--out", projectPath); err != nil {
		return nil, fmt.Errorf("wrappedfilm: build project: %w", err)
	}

	bloodshotEnv := map[string]string{}
	if cfg.ProjectRender != "" {
		bloodshotEnv["BLOODSHOT_PROJECT_RENDER"] = cfg.ProjectRender
	}
	if cfg.LDPath != "" {
		existing := os.Getenv("LD_LIBRARY_PATH")
		if existing != "" {
			bloodshotEnv["LD_LIBRARY_PATH"] = cfg.LDPath + ":" + existing
		} else {
			bloodshotEnv["LD_LIBRARY_PATH"] = cfg.LDPath
		}
	}
	silentPath := filepath.Join(workDir, "silent.mp4")
	if _, err := runCommand(ctx, workDir, bloodshotEnv, cfg.Bloodshot, "project", "render", projectPath,
		"--from", "0", "--to", strconv.Itoa(cfg.Frames), "-o", silentPath); err != nil {
		return nil, fmt.Errorf("wrappedfilm: render video: %w", err)
	}

	finalPath := filepath.Join(workDir, "film.mp4")
	audioAbs, err := filepath.Abs(cfg.AudioPath)
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: resolve audio: %w", err)
	}
	if _, err := runCommand(ctx, workDir, nil, cfg.FFmpeg, "-y", "-hide_banner", "-loglevel", "error",
		"-i", silentPath, "-i", audioAbs, "-c:v", "copy", "-c:a", "aac", "-b:a", "192k",
		"-ar", "48000", "-movflags", "+faststart", "-shortest", finalPath); err != nil {
		return nil, fmt.Errorf("wrappedfilm: mux audio: %w", err)
	}

	posterPath := filepath.Join(workDir, "poster.png")
	if _, err := runCommand(ctx, workDir, bloodshotEnv, cfg.Bloodshot, "project", "still", projectPath,
		"--at", "f"+strconv.Itoa(cfg.PosterFrame), "-o", posterPath); err != nil {
		return nil, fmt.Errorf("wrappedfilm: render poster: %w", err)
	}

	filmBytes, err := os.ReadFile(finalPath)
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: read film: %w", err)
	}
	if len(filmBytes) == 0 {
		return nil, errors.New("wrappedfilm: renderer produced an empty film")
	}
	posterBytes, err := os.ReadFile(posterPath)
	if err != nil {
		return nil, fmt.Errorf("wrappedfilm: read poster: %w", err)
	}
	if len(posterBytes) == 0 {
		return nil, errors.New("wrappedfilm: renderer produced an empty poster")
	}
	sum := sha256.Sum256(filmBytes)
	durationMS := (int64(cfg.Frames)*1000 + int64(cfg.FPS)/2) / int64(cfg.FPS)
	return &Result{
		Film:       filmBytes,
		Poster:     posterBytes,
		DurationMS: durationMS,
		Width:      cfg.Width,
		Height:     cfg.Height,
		Checksum:   hex.EncodeToString(sum[:]),
	}, nil
}

func runCommand(ctx context.Context, dir string, envAdd map[string]string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if len(envAdd) > 0 {
		cmd.Env = mergedEnv(envAdd)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(out.String())
		if len(text) > 500 {
			text = text[len(text)-500:]
		}
		if text != "" {
			return out.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, text)
		}
		return out.String(), fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out.String(), nil
}

func mergedEnv(overrides map[string]string) []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		key := entry
		if i := strings.IndexByte(entry, '='); i >= 0 {
			key = entry[:i]
		}
		if _, replaced := overrides[key]; replaced {
			continue
		}
		out = append(out, entry)
	}
	for key, value := range overrides {
		out = append(out, key+"="+value)
	}
	return out
}
