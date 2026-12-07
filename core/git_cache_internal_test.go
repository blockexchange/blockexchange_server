package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGitPruneCommits(t *testing.T) {
	old := WasmPackGitProtocols
	WasmPackGitProtocols = "file"
	t.Cleanup(func() { WasmPackGitProtocols = old })

	src := t.TempDir()
	gitT := func(env []string, args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		cmd.Env = append(cmd.Env, env...)
		out, err := cmd.CombinedOutput()
		assert.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	gitT(nil, "init", "--quiet")

	ctx := context.Background()
	cache := newGitRepoCache(t.TempDir())
	url := "file://" + src
	repo, err := cache.acquire(ctx, url)
	assert.NoError(t, err)

	commits := []string{}
	for i := range 11 {
		assert.NoError(t, os.WriteFile(filepath.Join(src, "init.lua"), []byte(strings.Repeat("x", i+1)), 0644))
		gitT(nil, "add", "-A")
		// distinct committer dates for the ordering
		gitT([]string{fmt.Sprintf("GIT_COMMITTER_DATE=2020-01-01T00:00:%02d", i)}, "commit", "--quiet", "-m", "c")
		commit := gitT(nil, "rev-parse", "HEAD")
		commits = append(commits, commit)
		assert.NoError(t, cache.ensureCommit(ctx, repo, url, commit))
	}
	cache.release(repo)

	// in use: not pruned
	repo, err = cache.acquire(ctx, url)
	assert.NoError(t, err)
	cache.maintain(ctx)
	refs, err := runGit(ctx, repo.dir, "for-each-ref", "--format=%(objectname)", gitCacheRefs)
	assert.NoError(t, err)
	assert.ElementsMatch(t, commits, strings.Fields(refs))
	cache.release(repo)

	old_max := WasmGitCacheMaxCommits
	WasmGitCacheMaxCommits = 5
	t.Cleanup(func() { WasmGitCacheMaxCommits = old_max })
	cache.maintain(ctx)

	refs, err = runGit(ctx, repo.dir, "for-each-ref", "--format=%(objectname)", gitCacheRefs)
	assert.NoError(t, err)
	assert.ElementsMatch(t, commits[6:], strings.Fields(refs))

	// the old commits are gone, the newest can still be archived
	_, err = runGit(ctx, repo.dir, "cat-file", "-e", commits[0]+"^{commit}")
	assert.Error(t, err)
	_, err = runGit(ctx, repo.dir, "archive", "--format=tar", commits[10])
	assert.NoError(t, err)
}

// the leftovers of a process that was killed during a fetch or an init don't break the cache
func TestGitCacheCrashLeftovers(t *testing.T) {
	old := WasmPackGitProtocols
	WasmPackGitProtocols = "file"
	t.Cleanup(func() { WasmPackGitProtocols = old })

	src := t.TempDir()
	gitT := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		assert.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	gitT("init", "--quiet")
	commit := func(content string) string {
		assert.NoError(t, os.WriteFile(filepath.Join(src, "init.lua"), []byte(content), 0644))
		gitT("add", "-A")
		gitT("commit", "--quiet", "-m", "c")
		return gitT("rev-parse", "HEAD")
	}

	ctx := context.Background()
	cache_dir := t.TempDir()
	cache := newGitRepoCache(cache_dir)
	url := "file://" + src

	c1 := commit("a")
	repo, err := cache.acquire(ctx, url)
	assert.NoError(t, err)
	assert.NoError(t, cache.ensureCommit(ctx, repo, url, c1))

	// killed fetch: git refuses to fetch while these exist
	stale := []string{
		filepath.Join(repo.dir, "shallow.lock"),
		filepath.Join(repo.dir, "objects", "pack", "tmp_pack_abc"),
	}
	for _, f := range stale {
		assert.NoError(t, os.WriteFile(f, []byte("x"), 0644))
	}
	c2 := commit("b")
	assert.NoError(t, cache.ensureCommit(ctx, repo, url, c2))
	for _, f := range stale {
		assert.NoFileExists(t, f)
	}
	cache.release(repo)

	// killed init: removed by the maintenance, recreated on the next use
	broken := filepath.Join(cache_dir, gitRepoKey(url+"-other"))
	assert.NoError(t, os.MkdirAll(broken, 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(broken, "HEAD"), []byte("ref: refs/heads/master\n"), 0644))
	assert.NoError(t, os.WriteFile(filepath.Join(repo.dir, "packed-refs.lock"), nil, 0644))
	cache.maintain(ctx)
	assert.NoDirExists(t, broken)
	assert.NoFileExists(t, filepath.Join(repo.dir, "packed-refs.lock"))
	assert.DirExists(t, repo.dir)

	// incomplete repository on use
	assert.NoError(t, os.Remove(filepath.Join(repo.dir, gitCacheUsedFile)))
	repo, err = cache.acquire(ctx, url)
	assert.NoError(t, err)
	assert.NoError(t, cache.ensureCommit(ctx, repo, url, c2))
	assert.FileExists(t, filepath.Join(repo.dir, gitCacheUsedFile))
	_, err = runGit(ctx, repo.dir, "cat-file", "-e", c1+"^{commit}")
	assert.Error(t, err, "recreated repository only has the fetched commit")
	cache.release(repo)
}
