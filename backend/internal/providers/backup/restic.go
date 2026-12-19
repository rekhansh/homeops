// Package backup implements BackupProvider engines (restic v1) supporting local-disk, S3, B2, and SFTP targets.
package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// Runner executes restic CLI invocations with isolated environment variables.
type Runner interface {
	Run(ctx context.Context, env []string, args ...string) ([]byte, error)
}

type osResticRunner struct{}

func (osResticRunner) Run(ctx context.Context, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "restic", args...)
	cmd.Env = append(os.Environ(), env...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return buf.Bytes(), fmt.Errorf("restic %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(buf.String()))
	}
	return buf.Bytes(), nil
}

// ResticProvider implements spi.BackupProvider using the Restic CLI.
type ResticProvider struct {
	mu       sync.RWMutex
	runner   Runner
	lookPath func(string) (string, error)
	settings map[string]any
	secrets  spi.SecretReader
}

// NewResticProvider constructs a Restic v1 BackupProvider.
func NewResticProvider() *ResticProvider {
	return &ResticProvider{
		runner:   osResticRunner{},
		lookPath: exec.LookPath,
		settings: map[string]any{},
	}
}

// Meta returns provider metadata and JSON Schema for Restic configuration.
func (p *ResticProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "restic",
		Category:     spi.CategoryBackup,
		DisplayName:  "Restic Backup Engine",
		Version:      "0.1.0",
		Description:  "Encrypted, deduplicated backups to Local Disk, S3/MinIO/R2, Backblaze B2, or SFTP.",
		Capabilities: []string{"local-disk", "s3", "b2", "sftp", "pre_hooks", "restore"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"targetKind":{"type":"string","title":"Default Target Kind","enum":["local-disk","s3","b2","sftp"],"default":"local-disk"},
				"repository":{"type":"string","title":"Repository Path / Bucket / SFTP URI","default":""},
				"resticPassword":{"type":"string","title":"Repository Encryption Password","format":"secret"},
				"accessKeyId":{"type":"string","title":"S3 Access Key ID / B2 Key ID","format":"secret"},
				"secretAccessKey":{"type":"string","title":"S3 Secret Access Key / B2 App Key","format":"secret"}
			}
		}`),
	}
}

// Configure stores default target settings and secret reader.
func (p *ResticProvider) Configure(_ context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if cfg != nil {
		p.settings = make(map[string]any, len(cfg))
		for k, v := range cfg {
			p.settings[k] = v
		}
	}
	p.secrets = secrets
	return nil
}

// HealthCheck verifies restic binary availability.
func (p *ResticProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	if _, err := p.lookPath("restic"); err != nil {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "restic binary not installed on host PATH",
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   "restic CLI available",
		CheckedAt: time.Now(),
	}, nil
}

// BuildRepositoryURI constructs a Restic repository string from target configuration.
func BuildRepositoryURI(cfg map[string]any) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(strVal(cfg, "targetKind")))
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(strVal(cfg, "kind")))
	}
	repo := strings.TrimSpace(strVal(cfg, "repository"))
	path := strings.TrimSpace(strVal(cfg, "path"))
	bucket := strings.TrimSpace(strVal(cfg, "bucket"))
	endpoint := strings.TrimSpace(strVal(cfg, "endpoint"))
	host := strings.TrimSpace(strVal(cfg, "host"))
	user := strings.TrimSpace(strVal(cfg, "user"))

	switch kind {
	case "", "local", "local-disk":
		target := firstNonEmpty(repo, path)
		if target == "" {
			return "", fmt.Errorf("local-disk backup path is required")
		}
		return filepath.Clean(target), nil
	case "s3":
		if strings.HasPrefix(repo, "s3:") {
			return repo, nil
		}
		b := firstNonEmpty(bucket, repo)
		if b == "" {
			return "", fmt.Errorf("s3 bucket is required")
		}
		ep := firstNonEmpty(endpoint, "s3.amazonaws.com")
		ep = strings.TrimRight(ep, "/")
		if p := strings.Trim(path, "/"); p != "" {
			return fmt.Sprintf("s3:%s/%s/%s", ep, b, p), nil
		}
		return fmt.Sprintf("s3:%s/%s", ep, b), nil
	case "b2":
		if strings.HasPrefix(repo, "b2:") {
			return repo, nil
		}
		b := firstNonEmpty(bucket, repo)
		if b == "" {
			return "", fmt.Errorf("b2 bucket is required")
		}
		return fmt.Sprintf("b2:%s:%s", b, strings.Trim(path, "/")), nil
	case "sftp":
		if strings.HasPrefix(repo, "sftp:") {
			return repo, nil
		}
		if host == "" && repo != "" {
			return "sftp:" + repo, nil
		}
		if host == "" || path == "" {
			return "", fmt.Errorf("sftp host and path are required")
		}
		if user != "" {
			return fmt.Sprintf("sftp:%s@%s:%s", user, host, path), nil
		}
		return fmt.Sprintf("sftp:%s:%s", host, path), nil
	default:
		return "", fmt.Errorf("unsupported backup target kind %q", kind)
	}
}

func (p *ResticProvider) buildEnvAndRepo(ctx context.Context, overrideCfg map[string]any) (string, []string, error) {
	p.mu.RLock()
	merged := make(map[string]any, len(p.settings)+len(overrideCfg))
	for k, v := range p.settings {
		merged[k] = v
	}
	for k, v := range overrideCfg {
		merged[k] = v
	}
	sec := p.secrets
	p.mu.RUnlock()

	repo, err := BuildRepositoryURI(merged)
	if err != nil {
		return "", nil, err
	}

	var env []string
	env = append(env, "RESTIC_REPOSITORY="+repo)

	pass := p.resolveSecret(ctx, sec, merged, "resticPassword", "providers.backup.restic.resticPassword")
	if pass == "" {
		pass = "homeops-default-repo-key"
	}
	env = append(env, "RESTIC_PASSWORD="+pass)

	kind := strings.ToLower(strings.TrimSpace(firstNonEmpty(strVal(merged, "targetKind"), strVal(merged, "kind"))))
	ak := p.resolveSecret(ctx, sec, merged, "accessKeyId", "providers.backup.restic.accessKeyId")
	sk := p.resolveSecret(ctx, sec, merged, "secretAccessKey", "providers.backup.restic.secretAccessKey")
	switch kind {
	case "s3":
		if ak != "" {
			env = append(env, "AWS_ACCESS_KEY_ID="+ak)
		}
		if sk != "" {
			env = append(env, "AWS_SECRET_ACCESS_KEY="+sk)
		}
	case "b2":
		if ak != "" {
			env = append(env, "B2_ACCOUNT_ID="+ak)
		}
		if sk != "" {
			env = append(env, "B2_ACCOUNT_KEY="+sk)
		}
	}
	return repo, env, nil
}

func (p *ResticProvider) resolveSecret(ctx context.Context, reader spi.SecretReader, cfg map[string]any, field, fallbackKey string) string {
	if ref := strVal(cfg, field+"Ref"); ref != "" && reader != nil {
		if v, err := reader.Get(ctx, ref); err == nil && v != "" {
			return v
		}
	}
	if v := strVal(cfg, field); v != "" {
		return v
	}
	if reader != nil {
		if v, err := reader.Get(ctx, fallbackKey); err == nil && v != "" {
			return v
		}
	}
	return ""
}

// InitRepo initializes the Restic repository if it does not already exist.
func (p *ResticProvider) InitRepo(ctx context.Context, targetCfg map[string]any) error {
	repo, env, err := p.buildEnvAndRepo(ctx, targetCfg)
	if err != nil {
		return err
	}
	if !strings.Contains(repo, ":") || filepath.IsAbs(repo) {
		if mkErr := os.MkdirAll(repo, 0o700); mkErr != nil {
			return fmt.Errorf("create local backup directory: %w", mkErr)
		}
	}
	// Check if repository is already initialized before running init.
	if _, err := p.runner.Run(ctx, env, "snapshots", "--json", "--latest", "1"); err == nil {
		return nil
	}
	if _, err := p.runner.Run(ctx, env, "init"); err != nil {
		return fmt.Errorf("init restic repo %s: %w", repo, err)
	}
	return nil
}

// Snapshot creates a new Restic snapshot for appID across the provided paths.
func (p *ResticProvider) Snapshot(ctx context.Context, appID string, paths []string) (spi.SnapshotInfo, error) {
	if len(paths) == 0 {
		return spi.SnapshotInfo{}, fmt.Errorf("at least one backup path is required")
	}
	_, env, err := p.buildEnvAndRepo(ctx, nil)
	if err != nil {
		return spi.SnapshotInfo{}, err
	}

	args := []string{"backup", "--json", "--tag", "homeops", "--tag", "app:" + appID}
	args = append(args, paths...)
	out, err := p.runner.Run(ctx, env, args...)
	if err != nil {
		return spi.SnapshotInfo{}, err
	}

	snap := parseBackupSummary(out, appID)
	return snap, nil
}

// ListSnapshots lists snapshots for appID (or all homeops snapshots when appID is empty).
func (p *ResticProvider) ListSnapshots(ctx context.Context, appID string) ([]spi.SnapshotInfo, error) {
	_, env, err := p.buildEnvAndRepo(ctx, nil)
	if err != nil {
		return nil, err
	}
	args := []string{"snapshots", "--json"}
	if strings.TrimSpace(appID) != "" {
		args = append(args, "--tag", "app:"+strings.TrimSpace(appID))
	} else {
		args = append(args, "--tag", "homeops")
	}
	out, err := p.runner.Run(ctx, env, args...)
	if err != nil {
		return nil, err
	}
	return parseSnapshotList(out, appID)
}

// Restore restores snapshotID into destPath.
func (p *ResticProvider) Restore(ctx context.Context, snapshotID, destPath string) error {
	if strings.TrimSpace(snapshotID) == "" || strings.TrimSpace(destPath) == "" {
		return fmt.Errorf("snapshotId and destPath are required")
	}
	if err := os.MkdirAll(destPath, 0o755); err != nil {
		return fmt.Errorf("create restore destination: %w", err)
	}
	_, env, err := p.buildEnvAndRepo(ctx, nil)
	if err != nil {
		return err
	}
	_, err = p.runner.Run(ctx, env, "restore", snapshotID, "--target", destPath)
	return err
}

func parseBackupSummary(out []byte, appID string) spi.SnapshotInfo {
	snap := spi.SnapshotInfo{
		AppID:     appID,
		CreatedAt: time.Now().UTC(),
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var msg struct {
			MessageType         string `json:"message_type"`
			SnapshotID          string `json:"snapshot_id"`
			TotalBytesProcessed int64  `json:"total_bytes_processed"`
		}
		if json.Unmarshal([]byte(line), &msg) == nil && msg.MessageType == "summary" {
			snap.ID = msg.SnapshotID
			snap.SizeBytes = msg.TotalBytesProcessed
		}
	}
	if snap.ID == "" {
		snap.ID = fmt.Sprintf("snap_%d", time.Now().Unix())
	}
	return snap
}

func parseSnapshotList(out []byte, fallbackAppID string) ([]spi.SnapshotInfo, error) {
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var raw []struct {
		ID      string    `json:"id"`
		ShortID string    `json:"short_id"`
		Time    time.Time `json:"time"`
		Tags    []string  `json:"tags"`
	}
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		return nil, fmt.Errorf("parse restic snapshots: %w", err)
	}
	outList := make([]spi.SnapshotInfo, 0, len(raw))
	for _, r := range raw {
		id := r.ShortID
		if id == "" {
			id = r.ID
		}
		appID := fallbackAppID
		for _, tag := range r.Tags {
			if after, ok := strings.CutPrefix(tag, "app:"); ok {
				appID = after
				break
			}
		}
		outList = append(outList, spi.SnapshotInfo{
			ID:        id,
			AppID:     appID,
			CreatedAt: r.Time,
		})
	}
	return outList, nil
}

func strVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("%v", v))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
