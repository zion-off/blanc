package plugindist

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	repoPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9._-]+$`)
	folderPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

type Ref struct {
	Repo    string
	Folder  string
	Name    string
	Version string
}

func (r Ref) Official() bool { return r.Repo == "" && r.Folder == "" }

func ParseRef(arg string) (Ref, error) {
	target, version, hasVersion := strings.Cut(arg, "@")
	ref := Ref{}
	if hasVersion && version != "latest" {
		normalized, ok := NormalizeVersion(version)
		if !ok {
			return Ref{}, fmt.Errorf("'%s' is not a plugin version such as 0.2.0 or v0.2.0; use @latest for the latest release", arg)
		}
		ref.Version = normalized
	}
	target = strings.TrimPrefix(strings.TrimPrefix(target, "https://"), "github.com/")
	if !strings.Contains(target, "/") {
		ref.Name = target
		return ref, nil
	}
	parts := strings.Split(target, "/")
	repo := strings.Join(parts[:2], "/")
	if !repoPattern.MatchString(repo) {
		return Ref{}, notARef(arg)
	}
	for _, segment := range parts[2:] {
		if segment == "." || segment == ".." || !folderPattern.MatchString(segment) {
			return Ref{}, notARef(arg)
		}
	}
	ref.Folder = strings.Join(parts[2:], "/")
	if !strings.EqualFold(repo, Repository) {
		ref.Repo = repo
	}
	return ref, nil
}

func notARef(arg string) error {
	return fmt.Errorf("'%s' is not a plugin name or a GitHub path such as owner/repo or owner/repo/folder", arg)
}
