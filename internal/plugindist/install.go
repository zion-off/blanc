package plugindist

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const downloadWindow = 10 * time.Minute

type Installer struct {
	source Opener
	log    *slog.Logger
}

func NewInstaller(source Opener, log *slog.Logger) *Installer {
	return &Installer{source: source, log: logger(log)}
}

func (i *Installer) Install(ctx context.Context, p Plugin, dir string) (string, error) {
	started := time.Now()
	log := i.log.With("plugin", p.Name, "version", p.Version, "dir", dir)
	log.InfoContext(ctx, "plugin install started", "archive", p.Archive)
	scratch, err := os.MkdirTemp("", "blanc-plugin-")
	if err != nil {
		return "", fmt.Errorf("create a temporary directory: %w", err)
	}
	defer os.RemoveAll(scratch)

	archivePath := filepath.Join(scratch, p.ArchiveName)
	if err := i.fetchVerified(ctx, p, archivePath, log); err != nil {
		log.ErrorContext(ctx, "plugin install failed", "step", "download", "error", err)
		return "", err
	}
	path, err := i.place(ctx, p, archivePath, dir)
	if err != nil {
		log.ErrorContext(ctx, "plugin install failed", "step", "place", "error", err)
		return "", err
	}
	log.InfoContext(ctx, "plugin installed", "path", path, "elapsed", time.Since(started))
	return path, nil
}

func (i *Installer) fetchVerified(ctx context.Context, p Plugin, archivePath string, log *slog.Logger) error {
	ctx, cancel := context.WithTimeout(ctx, downloadWindow)
	defer cancel()
	err := i.download(ctx, p, archivePath, log)
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("download %s: gave up after %s", p.ArchiveName, downloadWindow)
	}
	return err
}

func (i *Installer) download(ctx context.Context, p Plugin, archivePath string, log *slog.Logger) error {
	want, err := i.published(ctx, p)
	if err != nil {
		return err
	}
	body, err := i.source.Open(ctx, p.Archive)
	if err != nil {
		return fmt.Errorf("download %s: %w", p.ArchiveName, err)
	}
	defer body.Close()
	out, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer out.Close()
	got, err := copyHashed(out, body)
	if err != nil {
		return fmt.Errorf("download %s: %w", p.ArchiveName, err)
	}
	if err := out.Close(); err != nil {
		return err
	}
	log.DebugContext(ctx, "plugin archive checked", "want", want, "got", got)
	if got != want {
		return fmt.Errorf("the checksum of %s does not match the published one", p.ArchiveName)
	}
	return nil
}

func (i *Installer) published(ctx context.Context, p Plugin) (string, error) {
	body, err := i.source.Open(ctx, p.Checksums)
	if err != nil {
		return "", fmt.Errorf("download the checksums of %s: %w", p.ArchiveName, err)
	}
	defer body.Close()
	return checksumFor(body, p.ArchiveName)
}

func (i *Installer) place(ctx context.Context, p Plugin, archivePath, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	staged, err := os.CreateTemp(dir, "."+p.Program()+".")
	if err != nil {
		return "", fmt.Errorf("write into %s: %w", dir, err)
	}
	defer os.Remove(staged.Name())
	size, err := extractProgram(archivePath, p.Program(), staged)
	if err != nil {
		staged.Close()
		return "", fmt.Errorf("unpack %s: %w", p.ArchiveName, err)
	}
	if err := staged.Chmod(0o755); err != nil {
		staged.Close()
		return "", err
	}
	if err := staged.Close(); err != nil {
		return "", err
	}
	target := filepath.Join(dir, p.Program())
	if err := os.Rename(staged.Name(), target); err != nil {
		return "", fmt.Errorf("install %s: %w", target, err)
	}
	i.log.DebugContext(ctx, "plugin program written", "path", target, "bytes", size)
	return target, nil
}
