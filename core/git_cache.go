package core

import (
	"archive/tar"
	"blockexchange/metrics"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

// local cache of the git repositories used in the wasm packs: one bare repository per url,
// only the needed commits are fetched (shallow) and the files are read from the object store without a checkout
//
//	<dir>/<sha256(url)>/            bare repository
//	<dir>/<sha256(url)>/bx-url      the url, for debugging
//	<dir>/<sha256(url)>/bx-used     touched on every use, for the eviction; written last on init, marks a complete repository
//	<dir>/<sha256(url)>.lock        flock: shared while a build uses the repository, exclusive for maintenance
//	<dir>/<sha256(url)>.fetch.lock  flock: exclusive while fetching into the repository
//
// the locks are files so several processes can share the cache dir (rolling deploys); the lock files stay
// when a repository is evicted, removing them would let two processes lock different files of the same name

var (
	// total size of the cached repositories, the least recently used ones are removed first
	WasmGitCacheMaxSize = int64(50 * 1024 * 1024 * 1024)
	// commits kept per repository, the oldest ones are removed once there are twice as many
	WasmGitCacheMaxCommits = 5
)

const (
	gitCacheURLFile  = "bx-url"
	gitCacheUsedFile = "bx-used"
	gitCacheRefs     = "refs/bx/"
	// upper limit for mod.conf / modpack.conf
	gitConfMaxSize = 64 * 1024
)

type gitRepoCache struct {
	dir string
}

type gitRepo struct {
	dir string
	// shared lock while in use, maintenance only runs without users
	lock *fileLock
}

func newGitRepoCache(dir string) *gitRepoCache {
	return &gitRepoCache{dir: dir}
}

func gitRepoKey(url string) string {
	h := sha256.Sum256([]byte(url))
	return hex.EncodeToString(h[:16])
}

// marks the repository as used, its commits stay available until release() is called,
// waits if the repository is being maintained
func (c *gitRepoCache) acquire(ctx context.Context, url string) (*gitRepo, error) {
	dir := filepath.Join(c.dir, gitRepoKey(url))
	lock, err := lockFile(ctx, dir+".lock", false)
	if err != nil {
		return nil, fmt.Errorf("lock git cache repository: %w", err)
	}
	return &gitRepo{dir: dir, lock: lock}, nil
}

func (c *gitRepoCache) release(repo *gitRepo) {
	repo.lock.unlock()
}

// claims the repository for maintenance (pruning, removal), nil if it is in use
func (c *gitRepoCache) tryMaintain(dir string) *fileLock {
	lock, err := tryLockFile(dir+".lock", true)
	if err != nil {
		logrus.WithError(err).WithField("dir", dir).Warn("git cache: lock failed")
		return nil
	}
	return lock
}

// true if the repository was initialized completely, false if missing or left over from an interrupted init
func gitCacheRepoComplete(dir string) bool {
	for _, name := range []string{"HEAD", gitCacheUsedFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

// removes the lock and temp files of git processes that were killed (crash, restart), only call
// while no other git process can write to the repository
func gitRemoveStaleFiles(dir string) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		// "shallow.lock", "packed-refs.lock", "refs/bx/<commit>.lock", "objects/pack/tmp_pack_*", "gc.pid"
		if strings.HasSuffix(name, ".lock") || strings.HasPrefix(name, "tmp_") || name == "gc.pid" {
			logrus.WithField("file", p).Debug("git cache: removing stale file")
			os.Remove(p)
		}
		return nil
	})
}

// makes sure the commit is in the local repository, fetches only that commit if it is missing
func (c *gitRepoCache) ensureCommit(ctx context.Context, repo *gitRepo, url, commit string) error {
	fetch_lock, err := lockFile(ctx, repo.dir+".fetch.lock", true)
	if err != nil {
		return fmt.Errorf("lock git cache repository: %w", err)
	}
	defer fetch_lock.unlock()

	created := false
	if !gitCacheRepoComplete(repo.dir) {
		os.RemoveAll(repo.dir)
		err = gitInitCacheRepo(ctx, repo.dir, url)
		if err != nil {
			os.RemoveAll(repo.dir)
			return err
		}
		created = true
	}
	now := time.Now()
	os.Chtimes(filepath.Join(repo.dir, gitCacheUsedFile), now, now)

	if !created {
		if _, err := runGit(ctx, repo.dir, "cat-file", "-e", commit+"^{commit}"); err == nil {
			metrics.WasmGitFetches.WithLabelValues("cached").Inc()
			return nil
		}
		// fetches hold the fetch lock, maintenance the exclusive lock and the readers don't write:
		// the lock files of a killed fetch would make every further fetch fail
		gitRemoveStaleFiles(repo.dir)
	}

	// the ref keeps the commit from being pruned, the existing refs are sent as "have"
	// so the remote only sends the objects that are not here yet
	_, err = runGit(ctx, repo.dir, "fetch", "--quiet", "--depth", "1", "--no-tags", "--no-write-fetch-head",
		"--end-of-options", url, "+"+commit+":"+gitCacheRefs+commit)
	if err != nil {
		metrics.WasmGitFetches.WithLabelValues("error").Inc()
		if created {
			os.RemoveAll(repo.dir)
		}
		return err
	}
	metrics.WasmGitFetches.WithLabelValues("remote").Inc()
	return nil
}

func gitInitCacheRepo(ctx context.Context, dir, url string) error {
	err := os.MkdirAll(dir, 0755)
	if err != nil {
		return err
	}
	_, err = runGit(ctx, dir, "init", "--bare", "--quiet")
	if err != nil {
		return err
	}
	for _, kv := range [][2]string{
		// garbage collection only in prune(), never in the background while a pack is read
		{"gc.auto", "0"},
		{"maintenance.auto", "false"},
		// fetched objects stay in packs: fewer files to walk for the size calculation
		{"fetch.unpackLimit", "1"},
	} {
		_, err = runGit(ctx, dir, "config", kv[0], kv[1])
		if err != nil {
			return err
		}
	}
	err = os.WriteFile(filepath.Join(dir, gitCacheURLFile), []byte(url+"\n"), 0644)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, gitCacheUsedFile), nil, 0644)
}

// value of the key in mod.conf or modpack.conf (the first one with a valid name), empty if none
func gitReadConfValue(ctx context.Context, repo *gitRepo, commit, file, key string) string {
	out, err := runGit(ctx, repo.dir, "ls-tree", "-l", "-z", "--end-of-options", commit, "--", file)
	if err != nil {
		return ""
	}
	// "<mode> <type> <object> <size>\t<name>\x00"
	meta, name, found := strings.Cut(strings.TrimSuffix(out, "\x00"), "\t")
	fields := strings.Fields(meta)
	if !found || name != file || len(fields) != 4 || fields[1] != "blob" || !strings.HasPrefix(fields[0], "100") {
		// missing, symlink, submodule or directory
		return ""
	}
	size, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || size > gitConfMaxSize {
		return ""
	}
	data, err := runGit(ctx, repo.dir, "cat-file", "blob", fields[2])
	if err != nil {
		return ""
	}
	return readConfValueFrom(strings.NewReader(data), key)
}

// copies the files of the commit into the archive below archive_dir ("git archive", applies export-ignore),
// skips symlinks and fails if more than budget bytes are written, returns the bytes written
func gitWriteTar(ctx context.Context, tw *tar.Writer, repo *gitRepo, commit, archive_dir string, budget int64) (int64, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "archive", "--format=tar", "--end-of-options", commit)
	cmd.Dir = repo.dir
	cmd.Env = gitEnv()
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	err = cmd.Start()
	if err != nil {
		return 0, err
	}

	size, copy_err := copyGitArchive(tw, stdout, archive_dir, budget)
	if copy_err != nil {
		cancel()
		cmd.Wait()
		return 0, copy_err
	}
	// drain the trailing padding so git doesn't fail on a closed pipe
	io.Copy(io.Discard, stdout)
	err = cmd.Wait()
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, fmt.Errorf("git archive failed: %s", strings.TrimSpace(stderr.String()))
	}
	return size, nil
}

func copyGitArchive(tw *tar.Writer, r io.Reader, archive_dir string, budget int64) (int64, error) {
	// the root folder isn't in the git archive
	err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: archive_dir + "/", Mode: 0755})
	if err != nil {
		return 0, err
	}

	tr := tar.NewReader(r)
	var size int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return size, nil
		}
		if err != nil {
			return 0, err
		}

		name := path.Clean(hdr.Name)
		if name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) {
			continue
		}
		out := &tar.Header{Name: path.Join(archive_dir, name), ModTime: hdr.ModTime}
		switch hdr.Typeflag {
		case tar.TypeDir:
			out.Typeflag, out.Mode, out.Name = tar.TypeDir, 0755, out.Name+"/"
		case tar.TypeReg:
			out.Typeflag, out.Mode, out.Size = tar.TypeReg, 0644, hdr.Size
			if hdr.Mode&0100 != 0 {
				out.Mode = 0755
			}
			size += hdr.Size
			if size > budget {
				return 0, invalidPack("pack exceeds the size limit of %d bytes", WasmPackMaxSize)
			}
		default:
			// symlinks could point outside of the repository, pax global header with the commit id
			continue
		}

		err = tw.WriteHeader(out)
		if err != nil {
			return 0, err
		}
		if out.Typeflag == tar.TypeReg {
			_, err = io.Copy(tw, tr)
			if err != nil {
				return 0, err
			}
		}
	}
}

// removes incomplete repositories and stale files, prunes old commits and removes the least recently used
// repositories until the cache fits WasmGitCacheMaxSize, repositories in use are skipped
func (c *gitRepoCache) maintain(ctx context.Context) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}

	type repoInfo struct {
		dir       string
		size      int64
		last_used time.Time
	}
	repos := []repoInfo{}
	var total int64
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(c.dir, e.Name())
		if lock := c.tryMaintain(dir); lock != nil {
			if !gitCacheRepoComplete(dir) {
				// interrupted init, nobody uses it
				logrus.WithField("dir", dir).Debug("git cache: removing incomplete repository")
				os.RemoveAll(dir)
				lock.unlock()
				continue
			}
			gitRemoveStaleFiles(dir)
			err = gitPruneCommits(ctx, dir, WasmGitCacheMaxCommits)
			if err != nil {
				logrus.WithError(err).WithField("dir", dir).Warn("git cache: prune failed")
			}
			lock.unlock()
		}

		size, err := dirSize(dir)
		if err != nil {
			continue
		}
		last_used := time.Time{}
		if info, err := os.Stat(filepath.Join(dir, gitCacheUsedFile)); err == nil {
			last_used = info.ModTime()
		}
		repos = append(repos, repoInfo{dir: dir, size: size, last_used: last_used})
		total += size
	}

	sort.Slice(repos, func(i, j int) bool { return repos[i].last_used.Before(repos[j].last_used) })
	for _, r := range repos {
		if total <= WasmGitCacheMaxSize {
			break
		}
		lock := c.tryMaintain(r.dir)
		if lock == nil {
			continue
		}
		logrus.WithFields(logrus.Fields{"dir": r.dir, "size": r.size}).Debug("git cache: evicting")
		err = os.RemoveAll(r.dir)
		lock.unlock()
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		total -= r.size
		metrics.WasmGitEvictions.Inc()
	}
	metrics.WasmGitCacheBytes.Set(float64(total))
}

// removes all but the newest (committer date) keep commits once there are more than 2*keep, the repository must not be in use
func gitPruneCommits(ctx context.Context, dir string, keep int) error {
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); err != nil {
		return nil
	}
	out, err := runGit(ctx, dir, "for-each-ref", "--sort=-committerdate", "--format=%(refname)", gitCacheRefs)
	if err != nil {
		return err
	}
	refs := strings.Fields(out)
	if len(refs) <= 2*keep {
		return nil
	}
	stdin := &strings.Builder{}
	for _, ref := range refs[keep:] {
		fmt.Fprintf(stdin, "delete %s\n", ref)
	}
	_, err = runGitStdin(ctx, dir, stdin.String(), "update-ref", "--stdin")
	if err != nil {
		return err
	}
	_, err = runGit(ctx, dir, "gc", "--quiet", "--prune=now")
	return err
}
