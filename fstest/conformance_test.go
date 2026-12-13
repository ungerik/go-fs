package fstest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	fs "unger.software/go-fs"
)

// TestRunConformance_Reference runs the whole suite against the
// reference implementation of newMemMock, which follows the contract,
// so every failing check would be a bug of the suite.
func TestRunConformance_Reference(t *testing.T) {
	for _, sep := range []string{"/", `\`} {
		t.Run("separator "+sep, func(t *testing.T) {
			ref, testDir := newMemMock(sep)
			RunConformance(t, ref, Config{
				Name:    "MockFileSystem",
				Prefix:  ref.Prefix(),
				TestDir: testDir,
			})
		})
	}
}

// TestRunConformance_Seeds verifies that the suite derives the names it
// needs from the seed: the custom seed of docs/reference-fstest.md,
// FlatSeed and an empty seed pass on a writable file system.
func TestRunConformance_Seeds(t *testing.T) {
	for name, seed := range map[string]Seed{
		"FlatSeed": FlatSeed(),
		"Custom": {
			"a.txt":     []byte("a"),
			"dir/b.txt": []byte("b"),
		},
		"Empty": {},
		"OnlyNested": {
			"x/y/z.bin": {0, 1, 2},
		},
		"WorkDirName": {
			"fstest-work": []byte("the suite must use another work directory"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			ref, testDir := newMemMock("/")
			RunConformance(t, ref, Config{TestDir: testDir, Seed: seed})
		})
	}
}

// TestRunConformance_ReadOnly runs the suite against a read-only
// reference that already contains the seed.
func TestRunConformance_ReadOnly(t *testing.T) {
	ctx := t.Context()
	ref, testDir := newMemMock("/")
	seed := DefaultSeed()
	for _, name := range seed.files() {
		path := ref.CleanPath(testDir, name)
		mustNoError(t, ref.MakeAllDirs(parentPath(path), 0), "MakeAllDirs")
		mustNoError(t, ref.WriteAll(ctx, path, seed[name], 0), "WriteAll(%q)", path)
	}
	ref.MockReadableWritable = func() (bool, bool) { return true, false }

	RunConformance(t, ref, Config{TestDir: testDir, Seed: seed})
}

// TestRunConformance_Leftovers verifies that a run passes after an earlier
// run that ended before its Cleanup sub-test, like when the test binary
// ran out of time: the suite overwrites the seed and removes its work
// directory before it starts, so every run starts the same.
func TestRunConformance_Leftovers(t *testing.T) {
	ctx := t.Context()
	ref, testDir := newMemMock("/")
	seed := DefaultSeed()
	for _, name := range seed.files() {
		path := ref.CleanPath(testDir, name)
		mustNoError(t, ref.MakeAllDirs(parentPath(path), 0), "MakeAllDirs")
		mustNoError(t, ref.WriteAll(ctx, path, []byte("modified by the earlier run"), 0), "WriteAll(%q)", path)
	}
	leftover := ref.CleanPath(testDir, "fstest-work", "dir", "left.txt")
	mustNoError(t, ref.MakeAllDirs(parentPath(leftover), 0), "MakeAllDirs")
	mustNoError(t, ref.WriteAll(ctx, leftover, []byte("left"), 0), "WriteAll(%q)", leftover)

	RunConformance(t, ref, Config{TestDir: testDir, Seed: seed})
}

// TestRunConformance_SkippedWriteSeed runs the suite with WriteSeed
// skipped by Config.Skip in a TestDir with an entry that is not the suite's:
// Cleanup must keep that entry, because WriteSeed didn't check TestDir,
// and remove only the work directory that the Write sub-test created.
//
// Value: protects=Cleanup neither deletes foreign entries nor leaves the work directory behind when WriteSeed is skipped; fails_when=Cleanup ignores testDirChecked or skips without removing the work directory; why_new=TestRunConformance_DeadlineNear skips WriteSeed before any write sub-test runs; seam=none; no_claim=remote backends
func TestRunConformance_SkippedWriteSeed(t *testing.T) {
	ctx := t.Context()
	ref, testDir := newMemMock("/")
	foreign := ref.CleanPath(testDir, "not-the-suites.txt")
	mustNoError(t, ref.MakeAllDirs(testDir, 0), "MakeAllDirs")
	mustNoError(t, ref.WriteAll(ctx, foreign, []byte("x"), 0), "WriteAll(%q)", foreign)
	// The suite closes ref, so its removals are recorded
	removed := map[string]bool{}
	remove := ref.MockRemove
	ref.MockRemove = func(filePath string) error {
		removed[filePath] = true
		return remove(filePath)
	}

	RunConformance(t, ref, Config{
		TestDir: testDir,
		Skip: func(name string) bool {
			top, _, _ := strings.Cut(name, "/")
			return top != "Write" && top != "Cleanup" && top != "Close"
		},
	})

	checkFalse(t, removed[foreign] || removed[testDir], "Cleanup must keep the entry that is not the suite's")
	work := ref.CleanPath(testDir, "fstest-work")
	checkTrue(t, removed[work], "Cleanup must remove the work directory %q", work)
}

func parentPath(p string) string {
	return p[:strings.LastIndexByte(p, '/')]
}

// TestRunConformance_Skip verifies that Config.Skip gets the names
// relative to the calling test and skips the sub-tests below a skipped one.
func TestRunConformance_Skip(t *testing.T) {
	ref, testDir := newMemMock("/")
	var asked []string
	RunConformance(t, ref, Config{
		TestDir: testDir,
		Skip: func(name string) bool {
			asked = append(asked, name)
			return name != "WriteSeed" && name != "Rename" && name != "Rename/Overwrite"
		},
	})
	for _, name := range []string{"Metadata", "WriteSeed", "ReadErrors", "Rename", "Rename/Overwrite", "Rename/Self", "Close"} {
		checkTrue(t, slices.Contains(asked, name), "Skip must be asked for %q, was asked for %q", name, asked)
	}
	for _, name := range asked {
		checkFalse(t, strings.HasPrefix(name, "ReadErrors/"), "Skip must not be asked for %q below the skipped ReadErrors", name)
	}
}

// violations are variants of the reference file system that each break
// one rule of the contract, with the sub-test of the suite that must fail.
var violations = map[string]struct {
	subTest string
	apply   func(ref *MockFullyFeaturedFileSystem)
}{
	// Not a violation of the file system, but of the contract of
	// Config.TestDir: an entry that is not the suite's must stop the
	// suite in WriteSeed before it writes or removes anything
	"ForeignEntryInTestDir": {"WriteSeed", func(ref *MockFullyFeaturedFileSystem) {
		if err := ref.MakeDir("/test/not-the-suites", 0); err != nil {
			panic(err)
		}
	}},
	// Also an entry in a directory of the seed, which Cleanup would remove
	"ForeignEntryInSeedDir": {"WriteSeed", func(ref *MockFullyFeaturedFileSystem) {
		for _, dir := range []string{"/test/sub", "/test/sub/not-the-suites"} {
			if err := ref.MakeDir(dir, 0); err != nil {
				panic(err)
			}
		}
	}},
	"ListDirMissingDirIsEmpty": {"ReadErrors/NotExist", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockListDir = func(ctx context.Context, dirPath string, patterns []string, callback func(*fs.FileInfo) error) error {
			return fs.RemoveErrDoesNotExist(base.ListDir(ctx, dirPath, patterns, callback))
		}
	}},
	"URIWithoutBoundary": {"ListDir", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockListDir = func(ctx context.Context, dirPath string, patterns []string, callback func(*fs.FileInfo) error) error {
			return base.ListDir(ctx, dirPath, patterns, func(info *fs.FileInfo) error {
				info.File = fs.File(strings.Replace(string(info.File), ref.Prefix()+"/", ref.Prefix(), 1))
				return callback(info)
			})
		}
	}},
	"ReadAllIgnoresContext": {"Canceled/ReadAll", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockReadAll = func(_ context.Context, filePath string) ([]byte, error) {
			return base.ReadAll(context.Background(), filePath)
		}
	}},
	"RemoveNonEmptyUntyped": {"WriteErrors/RemoveNonEmptyDir", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockRemove = func(filePath string) error {
			err := base.Remove(filePath)
			if errors.Is(err, fs.ErrDirectoryNotEmpty{}) {
				return errors.New("directory not empty")
			}
			return err
		}
	}},
	"WriterIgnoresDirectory": {"WriteErrors/IsDirectory", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockOpenWriter = func(filePath string, perm fs.Permissions) (io.WriteCloser, error) {
			w, err := base.OpenWriter(filePath, perm)
			if errors.Is(err, fs.ErrIsDirectory{}) {
				return nopWriteCloser{io.Discard}, nil
			}
			return w, err
		}
	}},
	"MoveMergesDirectories": {"MoveFileSystem/OntoDirectory", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockMove = func(ctx context.Context, filePath, destPath string) error {
			if info, err := ref.Stat(destPath); err == nil && info.IsDir {
				_, name := ref.pathHelper().SplitDirAndName(filePath)
				destPath = ref.CleanPath(destPath, name)
			}
			return base.Move(ctx, filePath, destPath)
		}
	}},
	"MoveIntoItselfUntyped": {"MoveFileSystem/IntoItself", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockMove = func(ctx context.Context, filePath, destPath string) error {
			if strings.HasPrefix(destPath, filePath+"/") {
				return errors.New("can't move into itself")
			}
			return base.Move(ctx, filePath, destPath)
		}
	}},
	"CopyIntoDirectory": {"CopyFileSystem/OntoDirectory", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockCopyFile = func(ctx context.Context, srcFile, destFile string) error {
			if info, err := ref.Stat(destFile); err == nil && info.IsDir {
				_, name := ref.pathHelper().SplitDirAndName(srcFile)
				destFile = ref.CleanPath(destFile, name)
			}
			return base.CopyFile(ctx, srcFile, destFile)
		}
	}},
	"AbortCommits": {"Abort/OpenWriter/NewFile", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockOpenWriter = func(filePath string, perm fs.Permissions) (io.WriteCloser, error) {
			w, err := base.OpenWriter(filePath, perm)
			if err != nil {
				return nil, err
			}
			return committingAborter{w}, nil
		}
	}},
	"ValidateNameUnwrapped": {"ValidateName", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockValidateName = func(name string) error {
			if strings.Contains(name, ":") {
				return errors.New("no colons")
			}
			return nil
		}
	}},
	"ValidateNameRejectsPlainNames": {"ValidateName", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockValidateName = func(name string) error { return os.ErrInvalid }
	}},
	"ValidateNameAcceptsUnwritable": {"ValidateName/Accepted", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		ref.MockOpenWriter = func(filePath string, perm fs.Permissions) (io.WriteCloser, error) {
			if strings.Contains(filePath, ":") {
				return nil, errors.New("no colons")
			}
			return base.OpenWriter(filePath, perm)
		}
	}},
	"ValidateNameListsOtherName": {"ValidateName/Accepted", func(ref *MockFullyFeaturedFileSystem) {
		// Like a server that lists decomposed names
		base := *ref
		ref.MockListDir = func(ctx context.Context, dirPath string, patterns []string, callback func(*fs.FileInfo) error) error {
			return base.ListDir(ctx, dirPath, patterns, func(info *fs.FileInfo) error {
				if strings.HasSuffix(dirPath, "validate-name") {
					info.Name = strings.ReplaceAll(info.Name, "\u00f6", "o\u0308")
				}
				return callback(info)
			})
		}
	}},
	"ValidateNameLongError": {"ValidateName", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockValidateName = func(name string) error {
			if strings.Contains(name, ":") {
				return fmt.Errorf("%w: %q", os.ErrInvalid, name)
			}
			return nil
		}
	}},
	"ValidateNameAcceptsMangled": {"ValidateName/Accepted", func(ref *MockFullyFeaturedFileSystem) {
		// Like Windows, which removes a trailing dot
		base := *ref
		ref.MockOpenWriter = func(filePath string, perm fs.Permissions) (io.WriteCloser, error) {
			return base.OpenWriter(strings.TrimSuffix(filePath, "."), perm)
		}
	}},
	"MoveRemovesCaseAlias": {"Aliases/Move/OtherCase", func(ref *MockFullyFeaturedFileSystem) {
		// A server that matches names ignoring case and moves by copying
		// and removing the source, which removes the copy onto itself
		base := *ref
		lower := strings.ToLower
		ref.MockStat = func(filePath string) (*fs.FileInfo, error) { return base.Stat(lower(filePath)) }
		ref.MockOpenReader = func(filePath string) (io.ReadCloser, error) { return base.MockOpenReader(lower(filePath)) }
		ref.MockOpenWriter = func(filePath string, perm fs.Permissions) (io.WriteCloser, error) {
			return base.OpenWriter(lower(filePath), perm)
		}
		ref.MockMakeDir = func(dirPath string, perm fs.Permissions) error { return base.MakeDir(lower(dirPath), perm) }
		ref.MockRemove = func(filePath string) error { return base.Remove(lower(filePath)) }
		ref.MockMove = func(ctx context.Context, filePath, destPath string) error {
			r, err := ref.OpenReader(filePath)
			if err != nil {
				return err
			}
			data, err := io.ReadAll(r)
			if err = errors.Join(err, r.Close()); err != nil {
				return err
			}
			w, err := ref.OpenWriter(destPath, 0)
			if err != nil {
				return err
			}
			_, err = w.Write(data)
			if err = errors.Join(err, w.Close()); err != nil {
				return err
			}
			return ref.Remove(filePath)
		}
	}},
	"WatchSilent": {"Watch", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockWatch = func(string, func(fs.File, fs.Event)) (func() error, error) {
			return func() error { return nil }, nil
		}
	}},
	"SetUserFails": {"Ownership/User", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockUser = func(string) (string, error) { return "user", nil }
		ref.MockSetUser = func(string, string) error { return errors.New("denied") }
	}},
	"IsHiddenDisagrees": {"Hidden", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockIsHidden = func(string) bool { return false }
	}},
	"RelPathWrong": {"PathInterfaces/AbsPath", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockRelPath = func(string, string) (string, error) { return "wrong", nil }
	}},
	"VolumeNameNotPrefix": {"PathInterfaces/VolumeName", func(ref *MockFullyFeaturedFileSystem) {
		ref.MockVolumeName = func(string) string { return "X:" }
	}},
	"StatAfterCloseNotExist": {"Close/Stat", func(ref *MockFullyFeaturedFileSystem) {
		base := *ref
		closed := false
		ref.MockClose = func() error {
			closed = true
			return base.MockClose()
		}
		ref.MockStat = func(filePath string) (*fs.FileInfo, error) {
			if closed {
				return nil, fs.NewErrDoesNotExist(ref.file(filePath))
			}
			return base.Stat(filePath)
		}
	}},
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// committingAborter commits the written data even when it is aborted.
type committingAborter struct{ io.WriteCloser }

func (w committingAborter) Abort() error { return w.Close() }

// onlyRun returns a Config.Skip function that runs only the sub-test
// target with its parents and children, and the seed setup.
func onlyRun(target string) func(string) bool {
	return func(name string) bool {
		run := name == "WriteSeed" ||
			name == target ||
			strings.HasPrefix(target, name+"/") ||
			strings.HasPrefix(name, target+"/")
		return !run
	}
}

// TestRunConformance_DetectsViolations runs the suite for every entry of
// violations in a subprocess, because the suite must fail there, and
// checks that the sub-test of the broken rule failed.
func TestRunConformance_DetectsViolations(t *testing.T) {
	for name, violation := range violations {
		t.Run(name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestViolationHelper$", "-test.v", "-test.count=1")
			cmd.Env = append(os.Environ(), "FSTEST_VIOLATION="+name)
			output, err := cmd.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("the suite must fail for the violation %s, got error %v and output:\n%s", name, err, output)
			}
			failed := "--- FAIL: TestViolationHelper/" + violation.subTest + " "
			checkTrue(t, strings.Contains(string(output), failed), "the output must contain %q:\n%s", failed, output)
		})
	}
}

// TestRunConformance_DeadlineNear runs the suite in a subprocess whose
// deadline leaves less than its deadlineReserve: it must skip its sub-tests,
// fail with an error that asks for a longer -timeout instead of panicking
// when the time is up, and still run Close. Cleanup must remove nothing,
// because the skipped WriteSeed didn't check that TestDir holds only the
// entries of the suite.
func TestRunConformance_DeadlineNear(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestDeadlineNearHelper$", "-test.v", "-test.count=1", "-test.timeout=1h")
	cmd.Env = append(os.Environ(), "FSTEST_DEADLINE_NEAR=1")
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("the suite must fail when the deadline is near, got error %v and output:\n%s", err, output)
	}
	for _, want := range []string{
		"run go test with a longer -timeout",
		"--- SKIP: TestDeadlineNearHelper/Metadata ",
		"--- SKIP: TestDeadlineNearHelper/WriteSeed ",
		"--- SKIP: TestDeadlineNearHelper/Cleanup ",
		"--- PASS: TestDeadlineNearHelper/Close ",
	} {
		checkTrue(t, strings.Contains(string(output), want), "the output must contain %q:\n%s", want, output)
	}
	checkFalse(t, strings.Contains(string(output), "panic:"), "the suite must not panic:\n%s", output)
	checkFalse(t, strings.Contains(string(output), foreignEntryRemoved), "Cleanup must not remove an entry that is not the suite's:\n%s", output)
}

// TestRunConformance_ShortTimeout runs a suite that takes milliseconds
// in a subprocess with a -timeout of 20 seconds, shorter than the reserve
// of a minute that the deadline guard keeps for a slow file system:
// the guard must scale the reserve down and let the suite pass.
//
// Value: protects=fast suites pass under short timeouts like the 30s default of editors; fails_when=the reserve of the deadline guard is fixed at a minute; why_new=the other deadline tests use the default -timeout of 10m; seam=none; no_claim=slow remote file systems
func TestRunConformance_ShortTimeout(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRunConformance_Leftovers$", "-test.count=1", "-test.timeout=20s")
	output, err := cmd.CombinedOutput()
	checkNoError(t, err, "the suite must pass with a short -timeout:\n%s", output)
	checkEqual(t, time.Minute, deadlineReserve(time.Hour), "the reserve of a long deadline")
	checkEqual(t, 2*time.Second, deadlineReserve(20*time.Second), "the reserve of a short deadline")
}

// TestRunConformance_DeadlineEstimate checks the estimate of the deadline
// guard of conformance.run: run records the longest top level sub-test,
// and the deadline is near when it leaves less than that plus the
// reserve, so a slow sub-test of a remote file system can't run past
// the deadline and skip the Cleanup sub-test.
//
// Value: protects=a slow sub-test can't run past -timeout and skip Cleanup; fails_when=deadlineNear ignores the longest sub-test or run stops recording it; why_new=TestRunConformance_DeadlineNear only triggers on the reserve alone; seam=none; no_claim=the exact reserve value
func TestRunConformance_DeadlineEstimate(t *testing.T) {
	deadline, ok := t.Deadline()
	if !ok {
		t.Skip("the test binary has no deadline (-timeout 0)")
	}
	c := &conformance{t: t, names: map[*testing.T]string{}, reserve: deadlineReserve(time.Until(deadline))}
	checkFalse(t, c.deadlineNear(), "a deadline further away than the reserve must not be near")

	c.run(t, "Slow", func(t *testing.T) { time.Sleep(10 * time.Millisecond) })
	checkTrue(t, c.longest >= 10*time.Millisecond, "run must record the duration of a top level sub-test, got %s", c.longest)
	c.run(t, "Quick", func(t *testing.T) {})
	checkTrue(t, c.longest >= 10*time.Millisecond, "run must keep the longest duration, got %s", c.longest)

	// A sub-test as long as the time left would run past the deadline
	c.longest = time.Until(deadline)
	checkTrue(t, c.deadlineNear(), "the deadline must be near when the longest sub-test so far doesn't fit before it")
	checkFalse(t, c.outOfTime, "deadlineNear must not change the state of the suite")
}

// foreignEntryRemoved is the error of TestDeadlineNearHelper
// when the suite removed an entry of TestDir that is not its own.
const foreignEntryRemoved = "the entry that is not the suite's was removed"

// TestDeadlineNearHelper runs the suite with a deadlineReserve longer
// than the -test.timeout of TestRunConformance_DeadlineNear, in a TestDir
// with an entry that is not the suite's.
func TestDeadlineNearHelper(t *testing.T) {
	if os.Getenv("FSTEST_DEADLINE_NEAR") == "" {
		t.Skip("only runs in the subprocess of TestRunConformance_DeadlineNear")
	}
	deadlineReserve = func(time.Duration) time.Duration { return 2 * time.Hour }
	ref, testDir := newMemMock("/")
	foreign := ref.CleanPath(testDir, "not-the-suites.txt")
	mustNoError(t, ref.WriteAll(t.Context(), foreign, []byte("x"), 0), "WriteAll(%q)", foreign)
	// The suite closes the file system, so a Stat after it can't check the
	// foreign file. Every removal of the mock, RemoveAll included, ends in Remove.
	remove := ref.MockRemove
	ref.MockRemove = func(filePath string) error {
		if filePath == foreign || filePath == testDir {
			t.Error(foreignEntryRemoved)
		}
		return remove(filePath)
	}
	RunConformance(t, ref, Config{TestDir: testDir})
}

// TestViolationHelper runs the suite against a variant of the reference
// in the subprocess of TestRunConformance_DetectsViolations.
func TestViolationHelper(t *testing.T) {
	name := os.Getenv("FSTEST_VIOLATION")
	if name == "" {
		t.Skip("only runs in the subprocess of TestRunConformance_DetectsViolations")
	}
	violation, ok := violations[name]
	mustTrue(t, ok, "unknown violation %q", name)
	ref, testDir := newMemMock("/")
	violation.apply(ref)
	watchTimeout = 100 * time.Millisecond
	RunConformance(t, ref, Config{TestDir: testDir, Skip: onlyRun(violation.subTest)})
}
