package preview

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/task"
)

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	options := []string{"--no-replace-objects", "--literal-pathspecs"}
	command := task.Command(ctx, "git", append(options, args...)...)
	command.Dir = dir
	command.Env = append(command.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	raw, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return raw, nil
}

func GitRoot(ctx context.Context, cwd string) (string, error) {
	raw, err := git(ctx, cwd, "rev-parse", "--show-toplevel")
	return strings.TrimSuffix(string(raw), "\n"), err
}

func Commits(ctx context.Context, root string) ([]string, error) {
	raw, err := git(ctx, root, "rev-list", "--topo-order", "--all")
	return strings.Fields(string(raw)), err
}

func BlobAt(ctx context.Context, root, commit, path string) (string, error) {
	raw, err := git(ctx, root, "ls-tree", "-z", commit, "--", path)
	if err != nil {
		return "", err
	}
	header, name, ok := strings.Cut(strings.TrimSuffix(string(raw), "\x00"), "\t")
	fields := strings.Fields(header)
	if ok && name == path && len(fields) == 3 && fields[1] == "blob" &&
		(fields[0] == "100644" || fields[0] == "100755") {
		return fields[2], nil
	}
	return "", nil
}

func ReadBlob(ctx context.Context, root, oid string) ([]byte, error) {
	return git(ctx, root, "cat-file", "blob", oid)
}
