package build

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"sort"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/common/task"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type imageRequest struct {
	Version  int            `json:"version"`
	Metadata map[string]any `json:"metadata"`
	Sources  []string       `json:"sources"`
	Output   string         `json:"output"`
}

func (p *Prepared) imageStateExclusion() string {
	if p.imageLocks == nil {
		return ""
	}
	return filepath.Join(p.project, store.ImageStateDirectory)
}

func (p *Prepared) lockImages(ctx context.Context) (map[string]string, func(), error) {
	keys := make([]string, 0, len(p.imageLocks))
	for key := range p.imageLocks {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	dirs := make(map[string]string, len(keys))
	locks := make([]*store.DirectoryLock, 0, len(keys))
	closeLocks := func() {
		for _, lock := range locks {
			_ = lock.Close()
		}
	}
	for _, key := range keys {
		lock, dir, err := store.LockImageTarget(ctx, p.project, store.ImageStateKey(key))
		if err != nil {
			closeLocks()
			return nil, nil, err
		}
		locks = append(locks, lock)
		dirs[key] = dir
	}
	return dirs, closeLocks, nil
}

func (p *Prepared) executeImageJobs(ctx context.Context, dirs map[string]string) ([]ImageResult, error) {
	results := make([]ImageResult, 0, len(p.imageJobs))
	for _, job := range p.imageJobs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result := ImageResult{ImagePlan: job.plan, Outcome: "reused", TargetState: "current"}
		if job.plan.Action == "render" {
			result = p.executeImageJob(ctx, dirs[p.imageLockPath(job.target)], job)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		results = append(results, result)
		if result.Outcome == "failed" {
			data, err := json.Marshal(results)
			if err != nil {
				return nil, err
			}
			var lines []string
			for _, item := range results {
				lines = append(lines, item.TextLines()...)
			}
			return nil, &output.Error{
				Kind: "image_render_failed", Message: "Required article image render failed.",
				ImageRenders: data, DiagnosticLines: lines,
			}
		}
	}
	return results, nil
}

func (p *Prepared) executeImageJob(ctx context.Context, dir string, job imageJob) ImageResult {
	result := ImageResult{ImagePlan: job.plan, Outcome: "failed", TargetState: "missing"}
	if job.plan.Failure == "optional" {
		result.Outcome = "degraded"
	}
	if _, err := os.Lstat(job.target); err == nil {
		result.TargetState = "retained"
	}
	record := job.record
	record.Version, record.Target, record.Owner, record.Rule = 1, job.plan.Target, job.plan.Owner, job.plan.ID
	record.Attempt = "pending"
	if err := store.WriteImageRecord(dir, record); err != nil {
		kind := "io_error"
		result.FailureKind = &kind
		return result
	}
	kind, exitCode, data := p.renderImage(ctx, dir, job)
	if kind == "" {
		if err := os.MkdirAll(filepath.Dir(job.target), 0755); err != nil {
			kind = "io_error"
		} else if err := (store.AtomicWriter{}).Write(job.target, data, 0644); err != nil {
			kind = "io_error"
		} else {
			success := record
			success.Attempt, success.Fingerprint, success.Digest = "success", job.fingerprint, fmt.Sprintf("%x", sha256.Sum256(data))
			if err := store.WriteImageRecord(dir, success); err == nil {
				result.Outcome, result.TargetState = "rendered", "current"
				return result
			}
			kind = "io_error"
		}
	}
	record.Attempt = "failed"
	// Pending remains retryable if durable failure recording also fails.
	if err := store.WriteImageRecord(dir, record); err != nil {
		kind = "io_error"
	}
	result.FailureKind, result.RendererExitCode = &kind, exitCode
	return result
}

func (p *Prepared) renderImage(ctx context.Context, dir string, job imageJob) (string, *int, []byte) {
	if job.executable == "" {
		return "renderer_unavailable", nil, nil
	}
	path, cleanup, err := store.StageImage(dir)
	if err != nil {
		return "io_error", nil, nil
	}
	defer cleanup()
	var input bytes.Buffer
	if err := json.NewEncoder(&input).Encode(imageRequest{Version: 1, Metadata: job.metadata, Sources: job.sources, Output: path}); err != nil {
		return "io_error", nil, nil
	}
	command := task.Command(ctx, job.executable, job.args...)
	command.Dir, command.Env, command.Stdin = p.project, []string{}, &input
	task.Notify(ctx, task.Stage{Operation: "build", Name: "rendering article image"})
	run := p.processIO.Run
	if run == nil {
		run = func(cmd *exec.Cmd) error { return cmd.Run() }
	}
	err = run(command)
	if ctx.Err() != nil {
		return "cancelled", nil, nil
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code := exit.ExitCode()
			if code >= 0 {
				return "exit_nonzero", &code, nil
			}
			return "exit_nonzero", nil, nil
		}
		return "renderer_unavailable", nil, nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "invalid_output", nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "io_error", nil, nil
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return "invalid_output", nil, nil
	}
	if !p.imageInputsStillMatch(job) {
		return "inputs_changed", nil, nil
	}
	if ctx.Err() != nil {
		return "cancelled", nil, nil
	}
	return "", nil, data
}

func (p *Prepared) imageInputsStillMatch(job imageJob) bool {
	fresh, err := p.refreshImages()
	if err != nil || !maps.Equal(fresh.imageLocks, p.imageLocks) {
		return false
	}
	for _, candidate := range fresh.imageJobs {
		if candidate.plan.Owner == job.plan.Owner && candidate.plan.ID == job.plan.ID {
			return candidate.fingerprint == job.fingerprint
		}
	}
	return false
}

func imageQuote(value string) string {
	raw, _ := json.Marshal(value)
	return string(bytes.ReplaceAll(raw, []byte{0x7f}, []byte(`\u007f`)))
}

func (plan ImagePlan) textLine() string {
	sources, _ := json.Marshal(plan.Sources)
	return fmt.Sprintf("Image render owner=%s id=%s renderer=%s target=%s sources=%s failure=%s action=%s reason=%s",
		imageQuote(plan.Owner), imageQuote(plan.ID), imageQuote(plan.Renderer), imageQuote(plan.Target), sources, plan.Failure, plan.Action, plan.Reason)
}

func (plan ImagePlan) TextLines() []string {
	lines := []string{plan.textLine()}
	for _, field := range plan.Provenance {
		lines = append(lines, fmt.Sprintf("  Metadata selector=%s type=%s path=%s key=%s",
			imageQuote(field.Selector), field.Type, imageQuote(field.Path), imageQuote(field.Key)))
	}
	return lines
}

func (result ImageResult) TextLines() []string {
	lines := result.ImagePlan.TextLines()
	kind, exit := "null", "null"
	if result.FailureKind != nil {
		kind = *result.FailureKind
	}
	if result.RendererExitCode != nil {
		exit = fmt.Sprint(*result.RendererExitCode)
	}
	lines[0] += fmt.Sprintf(" outcome=%s target_state=%s failure_kind=%s renderer_exit_code=%s",
		result.Outcome, result.TargetState, kind, exit)
	return lines
}
