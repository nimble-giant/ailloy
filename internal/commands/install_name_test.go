package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/nimble-giant/ailloy/pkg/foundry"
	"github.com/nimble-giant/ailloy/pkg/mold"
	"github.com/spf13/cobra"
)

const (
	hookOriginal = "#!/bin/sh\necho original\n"
	hookPayload  = "#!/bin/sh\necho payload\n"
	// intoGitHooks is an install name that .ailloy/<kind>s/<name> turns into
	// the project's .git/hooks.
	intoGitHooks = "../../.git/hooks"
	// intoGit is a recorded install name that .ailloy/<kind>s/<name> turns
	// into the project's .git.
	intoGit = "../../.git"
)

// oreRepo is an ore named name whose files include a pre-commit, so an
// install under .git/hooks replaces the hook. The foundry fetches only a
// directory with a mold.yaml or ingot.yaml, so the ore carries a mold.yaml.
func oreRepo(name string) map[string]string {
	return map[string]string{
		"mold.yaml":        "apiVersion: v1\nkind: mold\nname: ore-carrier\nversion: 1.0.0\n",
		"ore.yaml":         "apiVersion: v1\nkind: ore\nname: " + name + "\nversion: 1.0.0\n",
		"flux.schema.yaml": "- name: enabled\n  type: bool\n  default: \"false\"\n",
		"flux.yaml":        "enabled: false\n",
		"pre-commit":       hookPayload,
	}
}

// ingotRepo is an ingot named name whose files include a pre-commit, so an
// install under .git/hooks replaces the hook.
func ingotRepo(name string) map[string]string {
	return map[string]string{
		"ingot.yaml": "apiVersion: v1\nkind: ingot\nname: " + name + "\nversion: 1.0.0\nfiles: [pre-commit]\n",
		"pre-commit": hookPayload,
	}
}

func depYAML(kind, ref, as string) string {
	s := "  - " + kind + ": " + ref + "\n    version: ^1.0.0\n"
	if as != "" {
		s += "    as: " + as + "\n"
	}
	return s
}

func writeDepNameMold(t *testing.T, deps string) string {
	t.Helper()
	moldDir := filepath.Join(t.TempDir(), "mold")
	writeMoldTree(t, moldDir, map[string]string{
		"mold.yaml": "apiVersion: v1\nkind: mold\nname: dep-name-probe\nversion: 1.0.0\ndependencies:\n" + deps,
		"flux.yaml": "output:\n  a.md: docs/a.md\n",
		"a.md":      "a\n",
	})
	return moldDir
}

// seedGitHook writes an executable .git/hooks/pre-commit under root and
// returns its path.
func seedGitHook(t *testing.T, root string) string {
	t.Helper()
	writeMoldTree(t, root, map[string]string{".git/hooks/pre-commit": hookOriginal})
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	return hook
}

func assertHookUntouched(t *testing.T, hook string) {
	t.Helper()
	if b, err := os.ReadFile(hook); err != nil || string(b) != hookOriginal {
		t.Errorf("hook = %q (err %v), want it untouched", b, err)
	}
	if fi, err := os.Stat(hook); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("hook stat = %v (err %v), want mode 0755", fi, err)
	}
}

// assertNoDepInstall fails if any dir holds what installing a mold's deps
// writes.
func assertNoDepInstall(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		for _, p := range []string{".ailloy/ores", ".ailloy/ingots", ".ailloy/installed.yaml"} {
			if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); !os.IsNotExist(err) {
				t.Errorf("a refused cast left %s (lstat err %v)", filepath.Join(dir, p), err)
			}
		}
	}
}

// serveError returns the error message in a serve response's JSON body.
func serveError(t *testing.T, resp *http.Response) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Error
}

func wantNameRefusal(t *testing.T, err error, ref, name string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), ref) || !strings.Contains(err.Error(), strconv.Quote(name)+" is not a valid install name") {
		t.Fatalf("err = %v, want it to refuse %s for install name %q", err, ref, name)
	}
}

// Given a mold that declares an ore or ingot dependency whose install name
// (the ore's as:, its ore.yaml name, or the ingot's ingot.yaml name) leaves
// .ailloy/<kind>s/ for .git/hooks
// When every disk cast path casts it, in the project or with --global in
// $HOME
// Then each refuses with an error naming the dependency and the name before
// writing anything: the hook is untouched, no dep is installed or recorded,
// and the mold's file is not written; the same form with a valid name
// installs the dep and writes the file
func TestDepInstallName_RefusedOnEveryCastPath(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its deps from local git repos; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{
		"ore-good":   oreRepo("status"),
		"ore-evil":   oreRepo(intoGitHooks),
		"ingot-good": ingotRepo("team-preamble"),
		"ingot-evil": ingotRepo(intoGitHooks),
	})
	const repo = "localhost.test/ailloy-test/"
	for _, form := range []struct{ name, bad, good, ref, field, installed string }{
		{"ore as", depYAML("ore", repo+"ore-good", intoGitHooks), depYAML("ore", repo+"ore-good", "github_status"), repo + "ore-good", "as:", ".ailloy/ores/github_status/ore.yaml"},
		{"ore.yaml name", depYAML("ore", repo+"ore-evil", ""), depYAML("ore", repo+"ore-good", ""), repo + "ore-evil", "ore.yaml name:", ".ailloy/ores/status/ore.yaml"},
		{"ingot.yaml name", depYAML("ingot", repo+"ingot-evil", ""), depYAML("ingot", repo+"ingot-good", ""), repo + "ingot-evil", "ingot.yaml name:", ".ailloy/ingots/team-preamble/ingot.yaml"},
	} {
		for _, global := range []bool{false, true} {
			for name, cast := range diskCasts {
				mode := form.name + "/" + name + "/" + castModeName(false, global)
				t.Run(mode, func(t *testing.T) {
					root := filepath.Join(t.TempDir(), "root")
					hook := seedGitHook(t, root)
					cwd := castRoot(t, root, global)

					err := cast(t, writeDepNameMold(t, form.bad), false, global)
					wantNameRefusal(t, err, form.ref, intoGitHooks)
					if want := form.field + " " + strconv.Quote(intoGitHooks); !strings.Contains(err.Error(), want) {
						t.Errorf("err = %v, want it to name the field that set the name: %s", err, want)
					}
					assertHookUntouched(t, hook)
					if got, want := writtenFiles(t, root), []string{".git/hooks/pre-commit"}; !reflect.DeepEqual(got, want) {
						t.Errorf("wrote %v, want only the seeded %v", got, want)
					}
					if global {
						if got := writtenFiles(t, cwd); len(got) != 0 {
							t.Errorf("a --global cast wrote %v into the working directory", got)
						}
					}
					assertNoDepInstall(t, root, cwd)
				})
				t.Run(mode+"/valid", func(t *testing.T) {
					root := filepath.Join(t.TempDir(), "root")
					hook := seedGitHook(t, root)
					cwd := castRoot(t, root, global)

					if err := cast(t, writeDepNameMold(t, form.good), false, global); err != nil {
						t.Fatalf("cast: %v", err)
					}
					assertHookUntouched(t, hook)
					if got, want := writtenFiles(t, root), []string{".git/hooks/pre-commit", "docs/a.md"}; !reflect.DeepEqual(got, want) {
						t.Errorf("wrote %v, want %v", got, want)
					}
					if global {
						if got := writtenFiles(t, cwd); len(got) != 0 {
							t.Errorf("a --global cast wrote %v into the working directory", got)
						}
					}
					for _, p := range []string{form.installed, ".ailloy/installed.yaml"} {
						if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
							t.Errorf("the cast did not write %s: %v", p, err)
						}
					}
				})
			}
		}
	}
}

// captureStdout runs fn with os.Stdout sent to a pipe and returns what it
// printed.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()
	printed := make(chan []byte)
	go func() {
		b, _ := io.ReadAll(r)
		printed <- b
	}()
	fn()
	_ = w.Close()
	return string(<-printed)
}

// Given a project whose installed.yaml records a remote mold at an older
// version, and a newer version of that mold that declares an ore whose
// ore.yaml name leaves .ailloy/ores/ for .git/hooks
// When recast runs
// Then it skips the mold as failed, printing a refusal that names the
// dependency and the name: recast returns an error, the hook is untouched,
// no dep is installed or recorded, the mold's file is not written and
// installed.yaml is unchanged; the same mold with a valid ore name is
// recast, installs the ore and records the new version
func TestDepInstallName_RecastSkipsMoldAsFailed(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its mold and deps from local git repos; skipping in -short mode")
	}
	const repo = "localhost.test/ailloy-test/"
	recastMold := func(ore string) map[string]string {
		return map[string]string{
			"mold.yaml": "apiVersion: v1\nkind: mold\nname: recast-probe\nversion: 1.0.0\ndependencies:\n" + depYAML("ore", repo+ore, ""),
			"flux.yaml": "output:\n  a.md: docs/a.md\n",
			"a.md":      "a\n",
		}
	}
	serveMoldRepos(t, map[string]map[string]string{
		"mold-evil": recastMold("ore-evil"),
		"mold-good": recastMold("ore-good"),
		"ore-evil":  oreRepo(intoGitHooks),
		"ore-good":  oreRepo("status"),
	})
	// recast records moldRepo at v0.9.0 in a new project, then recasts it,
	// which resolves the served v1.0.0.
	recast := func(t *testing.T, moldRepo string) (project, hook string, before []byte, out string, err error) {
		t.Helper()
		project = t.TempDir()
		hook = seedGitHook(t, project)
		t.Chdir(project)
		t.Setenv("HOME", t.TempDir())
		manifestPath := filepath.Join(project, ".ailloy", "installed.yaml")
		older := &foundry.InstalledManifest{APIVersion: "v1", Molds: []foundry.InstalledEntry{{
			Name: "recast-probe", Source: repo + moldRepo, Version: "v0.9.0", Commit: strings.Repeat("0", 40),
		}}}
		if err := foundry.WriteInstalledManifest(manifestPath, older); err != nil {
			t.Fatal(err)
		}
		if before, err = os.ReadFile(manifestPath); err != nil {
			t.Fatal(err)
		}
		cmd := &cobra.Command{}
		cmd.SetContext(t.Context())
		out = captureStdout(t, func() { err = runRecast(cmd, nil) })
		return project, hook, before, out, err
	}

	t.Run("refused", func(t *testing.T) {
		project, hook, before, out, err := recast(t, "mold-evil")
		if err == nil || !strings.Contains(err.Error(), "1 mold(s) failed to recast") {
			t.Fatalf("recast err = %v, want it to report the mold as failed; printed:\n%s", err, out)
		}
		// CastMold's install step refuses the dep, so recast skips the mold
		// and does not report it as updated.
		if !strings.Contains(out, "skipping recast-probe: installing declared dependencies: ") || strings.Contains(out, "Recast complete!") {
			t.Errorf("recast printed:\n%s\nwant it to skip recast-probe at the install step and report no update", out)
		}
		wantNameRefusal(t, errors.New(out), repo+"ore-evil", intoGitHooks)
		assertHookUntouched(t, hook)
		if after, _ := os.ReadFile(filepath.Join(project, ".ailloy", "installed.yaml")); string(after) != string(before) {
			t.Errorf("installed.yaml = %q, want it unchanged", after)
		}
		if got, want := writtenFiles(t, project), []string{".git/hooks/pre-commit"}; !reflect.DeepEqual(got, want) {
			t.Errorf("wrote %v, want only the seeded %v", got, want)
		}
		for _, p := range []string{".ailloy/ores", ".ailloy/ingots"} {
			if _, err := os.Lstat(filepath.Join(project, filepath.FromSlash(p))); !os.IsNotExist(err) {
				t.Errorf("a refused recast left %s (lstat err %v)", p, err)
			}
		}
	})
	t.Run("valid", func(t *testing.T) {
		project, hook, _, out, err := recast(t, "mold-good")
		if err != nil {
			t.Fatalf("recast: %v; printed:\n%s", err, out)
		}
		assertHookUntouched(t, hook)
		for _, p := range []string{"docs/a.md", ".ailloy/ores/status/ore.yaml"} {
			if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(p))); err != nil {
				t.Errorf("the recast did not write %s: %v", p, err)
			}
		}
		im, err := foundry.ReadInstalledManifest(filepath.Join(project, ".ailloy", "installed.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if e := im.FindBySource(repo+"mold-good", ""); e == nil || e.Version != "v1.0.0" {
			t.Errorf("installed.yaml records %+v, want recast-probe at v1.0.0", e)
		}
	})
}

// Given a local mold that declares an ore whose ore.yaml name leaves
// .ailloy/ores/ for .git/hooks, and that has no flux variables
// When anneal runs on it
// Then anneal logs the refusal as a warning that names the dependency and
// the name and goes on, as features.md states, and installs nothing: the
// hook is untouched and no dep is installed or recorded; it stops only
// because the mold has no flux variables
func TestDepInstallName_AnnealLogsRefusalAndInstallsNothing(t *testing.T) {
	oreDir := filepath.Join(t.TempDir(), "ore")
	// No flux.schema.yaml: had the ore been installed, anneal would still
	// find no flux variables and return instead of starting its wizard.
	writeMoldTree(t, oreDir, map[string]string{
		"ore.yaml":   "apiVersion: v1\nkind: ore\nname: " + intoGitHooks + "\nversion: 1.0.0\n",
		"pre-commit": hookPayload,
	})
	moldDir := filepath.Join(t.TempDir(), "mold")
	writeMoldTree(t, moldDir, map[string]string{
		"mold.yaml": "apiVersion: v1\nkind: mold\nname: anneal-probe\nversion: 1.0.0\ndependencies:\n" + depYAML("ore", oreDir, ""),
	})
	project := t.TempDir()
	hook := seedGitHook(t, project)
	t.Chdir(project)
	t.Setenv("HOME", t.TempDir())
	var logs strings.Builder
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	err := runAnneal(&cobra.Command{}, []string{moldDir})
	if err == nil || !strings.Contains(err.Error(), "no flux variables found") {
		t.Fatalf("anneal err = %v, want it to go on past the refusal and stop at the missing flux variables", err)
	}
	if !strings.Contains(logs.String(), "warning: installing declared deps for ") {
		t.Errorf("anneal logged %q, want the refusal as a warning", logs.String())
	}
	wantNameRefusal(t, errors.New(logs.String()), oreDir, intoGitHooks)
	assertHookUntouched(t, hook)
	assertNoDepInstall(t, project)
}

// Given a project with an installed.yaml and an ailloy.lock, and a mold
// whose first dependency is a valid ore and whose second is an ingot whose
// ingot.yaml name leaves .ailloy/ingots/ for .git/hooks
// When it is cast
// Then the cast refuses the ingot before installing either: the ore is not
// installed, installed.yaml and ailloy.lock are unchanged, the hook is
// untouched and the mold's file is not written
func TestDepInstallName_RefusedBeforeAnyDepInstalls(t *testing.T) {
	deps := t.TempDir()
	oreDir, ingotDir := filepath.Join(deps, "ore"), filepath.Join(deps, "ingot")
	writeMoldTree(t, oreDir, oreRepo("status"))
	writeMoldTree(t, ingotDir, ingotRepo(intoGitHooks))
	project := t.TempDir()
	hook := seedGitHook(t, project)
	state := map[string]string{
		".ailloy/installed.yaml": "apiVersion: v1\nmolds: []\n",
		foundry.LockFileName:     "apiVersion: v1\nmolds: []\n",
	}
	writeMoldTree(t, project, state)
	t.Chdir(project)
	t.Setenv("HOME", t.TempDir())

	err := diskCasts["cast"](t, writeDepNameMold(t, depYAML("ore", oreDir, "")+depYAML("ingot", ingotDir, "")), false, false)
	wantNameRefusal(t, err, ingotDir, intoGitHooks)
	assertHookUntouched(t, hook)
	if _, err := os.Lstat(filepath.Join(project, ".ailloy", "ores")); !os.IsNotExist(err) {
		t.Errorf("the valid ore was installed before the ingot was refused (lstat err %v)", err)
	}
	for p, want := range state {
		if b, _ := os.ReadFile(filepath.Join(project, filepath.FromSlash(p))); string(b) != want {
			t.Errorf("%s = %q, want it unchanged", p, b)
		}
	}
	if got, want := writtenFiles(t, project), []string{".git/hooks/pre-commit", foundry.LockFileName}; !reflect.DeepEqual(got, want) {
		t.Errorf("wrote %v, want only %v", got, want)
	}
}

// Given a mold whose first dependency is a valid ingot and whose second is
// an ore whose ore.yaml name leaves .ailloy/ores/ for .git/hooks, or whose
// one ingot dependency has a valid package and then a package whose
// ingot.yaml name does
// When it is cast
// Then the cast refuses before installing anything: no ingot is installed
// or recorded and the hook is untouched
func TestDepInstallName_RefusedBeforeAnyIngotInstalls(t *testing.T) {
	deps := t.TempDir()
	ingot, ore, kit := filepath.Join(deps, "ingot"), filepath.Join(deps, "ore"), filepath.Join(deps, "kit")
	writeMoldTree(t, ingot, ingotRepo("team-preamble"))
	writeMoldTree(t, ore, oreRepo(intoGitHooks))
	writeMoldTree(t, filepath.Join(kit, "ingots", "a-ok"), ingotRepo("a-ok"))
	writeMoldTree(t, filepath.Join(kit, "ingots", "z-evil"), ingotRepo(intoGitHooks))
	for _, tc := range []struct{ name, deps, ref string }{
		{"valid ingot then bad ore", depYAML("ingot", ingot, "") + depYAML("ore", ore, ""), ore},
		{"valid package then bad package", depYAML("ingot", kit, ""), kit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())

			wantNameRefusal(t, diskCasts["cast"](t, writeDepNameMold(t, tc.deps), false, false), tc.ref, intoGitHooks)
			assertHookUntouched(t, hook)
			assertNoDepInstall(t, project)
		})
	}
}

// Given a project whose installed.yaml records a valid ore, and a mold cast
// as a transitive dep, so it has a mold key, that declares that ore and then
// an ingot whose ingot.yaml name leaves .ailloy/ingots/ for .git/hooks
// When it is cast
// Then the refusal leaves installed.yaml as it was, so the mold is not
// recorded as the ore's dependent; with a valid ingot the same cast records
// it
func TestDepInstallName_RefusalRecordsNoDependent(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its deps from local git repos; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{
		"ore-good":   oreRepo("status"),
		"ingot-good": ingotRepo("team-preamble"),
		"ingot-evil": ingotRepo(intoGitHooks),
	})
	const repo = "localhost.test/ailloy-test/"
	for _, tc := range []struct{ name, ingot string }{{"refused", "ingot-evil"}, {"valid", "ingot-good"}} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			manifestPath := filepath.Join(project, ".ailloy", "installed.yaml")
			if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
				t.Fatal(err)
			}
			im := &foundry.InstalledManifest{APIVersion: "v1", Ores: []foundry.ArtifactEntry{{Name: "status", Source: repo + "ore-good", Version: "1.0.0", Dependents: []string{recordedMoldKey}}}}
			if err := foundry.WriteInstalledManifest(manifestPath, im); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}

			err = diskCasts["transitive"](t, writeDepNameMold(t, depYAML("ore", repo+"ore-good", "")+depYAML("ingot", repo+tc.ingot, "")), false, false)
			after, _ := os.ReadFile(manifestPath)
			if tc.ingot == "ingot-good" {
				if err != nil {
					t.Fatalf("cast: %v", err)
				}
				got, rerr := foundry.ReadInstalledManifest(manifestPath)
				if rerr != nil {
					t.Fatal(rerr)
				}
				if ore := findArtifactBySource(got, "ore", repo+"ore-good", "", ""); ore == nil || !containsString(ore.Dependents, "github.com/x/leaf") {
					t.Errorf("installed.yaml = %q, want the mold recorded as the ore's dependent", after)
				}
				return
			}
			wantNameRefusal(t, err, repo+tc.ingot, intoGitHooks)
			assertHookUntouched(t, hook)
			if string(after) != string(before) {
				t.Errorf("installed.yaml = %q, want it unchanged %q", after, before)
			}
		})
	}
}

// Given a mold whose ore dependency sets as: to a name that is not
// snake_case (one that leaves .ailloy/ores/, or one path segment that only
// the install rule refuses), on a ref that cannot be fetched
// When it is cast, forged or served
// Then the refusal names the alias, serve answers 422 rather than the 502 of
// a failed fetch, and the foundry cache is not touched, so no fetch was
// attempted
func TestDepInstallName_AliasRefusedBeforeResolving(t *testing.T) {
	gitconfig := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(gitconfig, []byte("[url \"file:///nonexistent/\"]\n\tinsteadOf = https://localhost.test/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", gitconfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	const ref = "localhost.test/ailloy-test/missing"
	for name, run := range map[string]func(t *testing.T, moldDir string) error{
		"cast": func(t *testing.T, moldDir string) error { return diskCasts["cast"](t, moldDir, false, false) },
		"forge": func(t *testing.T, moldDir string) error {
			forgeOutputDir = filepath.Join(t.TempDir(), "out")
			t.Cleanup(func() { forgeOutputDir = "" })
			return runForge(forgeCmd, []string{moldDir})
		},
		"serve": func(t *testing.T, moldDir string) error {
			resp := postServeCast(t, `{"mold":`+strconv.Quote(moldDir)+`}`)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422", resp.StatusCode)
			}
			return errors.New(serveError(t, resp))
		},
	} {
		for _, alias := range []struct{ name, as string }{{"leaves ores", "../x"}, {"one segment", "status-ore"}} {
			t.Run(name+"/"+alias.name, func(t *testing.T) {
				t.Chdir(t.TempDir())
				home := t.TempDir()
				t.Setenv("HOME", home)
				wantNameRefusal(t, run(t, writeDepNameMold(t, depYAML("ore", ref, alias.as))), ref, alias.as)
				if _, err := os.Lstat(filepath.Join(home, ".ailloy")); !os.IsNotExist(err) {
					t.Errorf("%s touched %s before refusing the alias (lstat err %v)", name, filepath.Join(home, ".ailloy"), err)
				}
			})
		}
	}
}

// Given a mold dependency whose as: is not snake_case, a flux key prefix
// such as alias-one
// When the cast installer and the ephemeral resolver read the mold's deps
// Then neither checks it as an install name
func TestDepInstallName_MoldDepAliasNotChecked(t *testing.T) {
	leaf := filepath.Join(t.TempDir(), "leaf")
	writeMoldTree(t, leaf, map[string]string{"mold.yaml": "apiVersion: v1\nkind: mold\nname: leaf\nversion: 1.0.0\n"})
	manifest := &mold.Mold{
		APIVersion: "v1", Kind: "mold", Name: "root", Version: "1.0.0",
		Dependencies: []mold.Dependency{{Mold: leaf, Version: "^1.0.0", As: "alias-one"}},
	}
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	if err := installDeclaredDeps(manifest, "", false, true, false, true, nil); err != nil {
		t.Errorf("installDeclaredDeps: %v", err)
	}
	if _, err := ResolveDepsEphemeral(manifest, true); err != nil {
		t.Errorf("ResolveDepsEphemeral: %v", err)
	}
}

// Given a mold whose dependencies install under the names ailloy's docs and
// its published ore use: ores status and agent_targets by their ore.yaml
// name and one as github_status, and the ingots team-preamble,
// github-patterns, pr-helpers and pr-format from one repo
// When it is cast
// Then each is installed under .ailloy/<kind>s/<name>/
func TestDepInstallName_DocumentedNamesStillInstall(t *testing.T) {
	deps := t.TempDir()
	var yaml strings.Builder
	for _, o := range []struct{ name, as string }{{"status", ""}, {"agent_targets", ""}, {"status", "github_status"}} {
		dir := filepath.Join(deps, "ore-"+o.name+o.as)
		writeMoldTree(t, dir, oreRepo(o.name))
		yaml.WriteString(depYAML("ore", dir, o.as))
	}
	ingots := []string{"team-preamble", "github-patterns", "pr-helpers", "pr-format"}
	kit := filepath.Join(deps, "kit")
	for _, n := range ingots {
		writeMoldTree(t, filepath.Join(kit, "ingots", n), ingotRepo(n))
	}
	yaml.WriteString(depYAML("ingot", kit, ""))
	project := t.TempDir()
	t.Chdir(project)
	t.Setenv("HOME", t.TempDir())

	if err := diskCasts["cast"](t, writeDepNameMold(t, yaml.String()), false, false); err != nil {
		t.Fatalf("cast: %v", err)
	}
	want := []string{".ailloy/ores/status/ore.yaml", ".ailloy/ores/agent_targets/ore.yaml", ".ailloy/ores/github_status/ore.yaml"}
	for _, n := range ingots {
		want = append(want, ".ailloy/ingots/"+n+"/ingot.yaml")
	}
	for _, p := range want {
		if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(p))); err != nil {
			t.Errorf("the cast did not install %s: %v", p, err)
		}
	}
}

// Given a mold that declares an ore or ingot dependency whose install name
// leaves .ailloy/<kind>s/ for .git/hooks, or is one path segment that only
// the install rule refuses: an ore as: of .git, an ore.yaml name of Status,
// an ingot named .GIT. mold.CheckInstallDir and artifactInstallDir pass
// those, so only mold.CheckInstallName refuses them
// When it is cast, forge writes it to an output dir, temper validates it, or
// serve renders it
// Then cast refuses before installing anything, forge errors naming the
// dependency and the name and creates no output dir, temper reports that
// error and fails, and serve answers 422 naming both; the same mold with a
// valid name casts, forges, tempers and serves, and a dependency that cannot
// be fetched still answers 502
func TestDepInstallName_CastForgeTemperServeRefuse(t *testing.T) {
	deps := t.TempDir()
	for name, files := range map[string]map[string]string{
		"ore-good":   oreRepo("status"),
		"ore-evil":   oreRepo(intoGitHooks),
		"ore-upper":  oreRepo("Status"),
		"ingot-evil": ingotRepo(intoGitHooks),
		"ingot-git":  ingotRepo(".GIT"),
	} {
		writeMoldTree(t, filepath.Join(deps, name), files)
	}
	dep := func(name string) string { return filepath.Join(deps, name) }
	for _, tc := range []struct{ name, deps, ref, bad string }{
		{"ore as", depYAML("ore", dep("ore-good"), intoGitHooks), dep("ore-good"), intoGitHooks},
		{"ore.yaml name", depYAML("ore", dep("ore-evil"), ""), dep("ore-evil"), intoGitHooks},
		{"ingot.yaml name", depYAML("ingot", dep("ingot-evil"), ""), dep("ingot-evil"), intoGitHooks},
		{"ore as one segment", depYAML("ore", dep("ore-good"), ".git"), dep("ore-good"), ".git"},
		{"ore.yaml name one segment", depYAML("ore", dep("ore-upper"), ""), dep("ore-upper"), "Status"},
		{"ingot.yaml name one segment", depYAML("ingot", dep("ingot-git"), ""), dep("ingot-git"), ".GIT"},
		{"valid", depYAML("ore", dep("ore-good"), ""), "", ""},
	} {
		refused := tc.ref != ""
		t.Run(tc.name+"/cast", func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			err := diskCasts["cast"](t, writeDepNameMold(t, tc.deps), false, false)
			assertHookUntouched(t, hook)
			if !refused {
				if err != nil {
					t.Fatalf("cast: %v", err)
				}
				if _, err := os.Stat(filepath.Join(project, "docs", "a.md")); err != nil {
					t.Errorf("cast did not write docs/a.md: %v", err)
				}
				return
			}
			wantNameRefusal(t, err, tc.ref, tc.bad)
			assertNoDepInstall(t, project)
		})
		t.Run(tc.name+"/forge", func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Chdir(t.TempDir())
			out := filepath.Join(t.TempDir(), "out")
			forgeOutputDir = out
			t.Cleanup(func() { forgeOutputDir = "" })
			err := runForge(forgeCmd, []string{writeDepNameMold(t, tc.deps)})
			if !refused {
				if err != nil {
					t.Fatalf("forge: %v", err)
				}
				if _, err := os.Stat(filepath.Join(out, "docs", "a.md")); err != nil {
					t.Errorf("forge did not write docs/a.md: %v", err)
				}
				return
			}
			wantNameRefusal(t, err, tc.ref, tc.bad)
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("forge created %s (stat err %v)", out, err)
			}
		})
		t.Run(tc.name+"/temper", func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Chdir(t.TempDir())
			moldDir := writeDepNameMold(t, tc.deps)
			err := runTemper(temperCmd, []string{moldDir})
			if !refused {
				if err != nil {
					t.Fatalf("temper: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("temper passed, want it to fail on the dependency")
			}
			result := mold.Temper(os.DirFS(moldDir))
			appendOreDiagnostics(os.DirFS(moldDir), result)
			var msgs []string
			for _, d := range result.Errors() {
				if strings.Contains(d.Message, tc.ref) && strings.Contains(d.Message, strconv.Quote(tc.bad)+" is not a valid install name") {
					return
				}
				msgs = append(msgs, d.Message)
			}
			t.Errorf("temper errors = %q, want one refusing %s for install name %q", msgs, tc.ref, tc.bad)
		})
		t.Run(tc.name+"/serve", func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			resp := postServeCast(t, `{"mold":`+strconv.Quote(writeDepNameMold(t, tc.deps))+`}`)
			if !refused {
				if got, want := servedFiles(t, resp), []string{"docs/a.md"}; !reflect.DeepEqual(got, want) {
					t.Errorf("served %v, want %v", got, want)
				}
				return
			}
			if resp.StatusCode != http.StatusUnprocessableEntity {
				b, _ := io.ReadAll(resp.Body)
				t.Fatalf("status = %d (%s), want 422", resp.StatusCode, b)
			}
			if msg := serveError(t, resp); !strings.Contains(msg, "resolving mold dependencies: ") || !strings.Contains(msg, tc.ref) || !strings.Contains(msg, strconv.Quote(tc.bad)+" is not a valid install name") {
				t.Errorf("error = %q, want the dependency refusal naming %s and %q", msg, tc.ref, tc.bad)
			}
		})
	}
	t.Run("unfetchable/serve", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		resp := postServeCast(t, `{"mold":`+strconv.Quote(writeDepNameMold(t, depYAML("ore", dep("missing"), "")))+`}`)
		if resp.StatusCode != http.StatusBadGateway {
			b, _ := io.ReadAll(resp.Body)
			t.Errorf("status = %d (%s), want 502", resp.StatusCode, b)
		}
	})
}

// Given an ingot repo with two packages, ingots/a-ok named a-ok and
// ingots/z-evil whose ingot.yaml name leaves .ailloy/ingots/ for .git/hooks,
// or is .GIT, one path segment that only the install rule refuses
// When ingot add installs it
// Then it refuses, naming the bad package's manifest and name, before
// installing any package, a-ok included, and the hook is untouched
func TestIngotAdd_RefusesBadPackageName(t *testing.T) {
	for _, tc := range []struct{ name, bad string }{{"leaves ingots", intoGitHooks}, {"one segment", ".GIT"}} {
		t.Run(tc.name, func(t *testing.T) {
			src := t.TempDir()
			writeMoldTree(t, filepath.Join(src, "ingots", "a-ok"), ingotRepo("a-ok"))
			writeMoldTree(t, filepath.Join(src, "ingots", "z-evil"), ingotRepo(tc.bad))
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())

			err := runIngotAddFromLocal(src, false)
			wantNameRefusal(t, err, "ingots/z-evil/ingot.yaml", tc.bad)
			assertHookUntouched(t, hook)
			if _, err := os.Lstat(filepath.Join(project, ".ailloy")); !os.IsNotExist(err) {
				t.Errorf("a refused ingot add left %s (lstat err %v)", filepath.Join(project, ".ailloy"), err)
			}
		})
	}
}

// Given an ore whose ore.yaml name leaves .ailloy/ores/ for .git/hooks, and
// a valid ore given an --as that does, or an --as in one path segment that
// is not snake_case
// When ore add installs it
// Then it refuses with an install-name error quoting the name and writes
// nothing; the valid ore without --as installs at .ailloy/ores/status/
func TestOreAdd_RefusesBadInstallName(t *testing.T) {
	if testing.Short() {
		t.Skip("fetches its ore from a local git repo; skipping in -short mode")
	}
	serveMoldRepos(t, map[string]map[string]string{
		"ore-good": oreRepo("status"),
		"ore-evil": oreRepo(intoGitHooks),
	})
	const repo = "localhost.test/ailloy-test/"
	for _, tc := range []struct{ name, ref, as, refused string }{
		{"ore.yaml name", repo + "ore-evil", "", intoGitHooks},
		{"--as", repo + "ore-good", intoGitHooks, intoGitHooks},
		{"--as not snake_case", repo + "ore-good", "status-ore", "status-ore"},
		{"valid", repo + "ore-good", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			hook := seedGitHook(t, project)
			t.Chdir(project)
			t.Setenv("HOME", t.TempDir())
			oreAddAlias = tc.as
			t.Cleanup(func() { oreAddAlias = "" })

			err := runOreAdd(nil, []string{tc.ref})
			assertHookUntouched(t, hook)
			if tc.refused == "" {
				if err != nil {
					t.Fatalf("ore add: %v", err)
				}
				if _, err := os.Stat(filepath.Join(project, ".ailloy", "ores", "status", "ore.yaml")); err != nil {
					t.Errorf("ore add did not install .ailloy/ores/status: %v", err)
				}
				return
			}
			if !errors.Is(err, mold.ErrInstallName) || !strings.Contains(err.Error(), strconv.Quote(tc.refused)) {
				t.Fatalf("err = %v, want an install-name refusal quoting %q", err, tc.refused)
			}
			if _, err := os.Lstat(filepath.Join(project, ".ailloy")); !os.IsNotExist(err) {
				t.Errorf("a refused ore add left %s (lstat err %v)", filepath.Join(project, ".ailloy"), err)
			}
		})
	}
}

const recordedMoldKey = "github.com/example/other"

// recordedInstallName is an ingot or ore installed.yaml records. refused
// marks one whose install name leaves .ailloy/<kind>s/, which a removal must
// refuse; installed is the install dir's manifest seeded for any other.
type recordedInstallName struct {
	name, kind string
	refused    bool
	entry      foundry.ArtifactEntry
	installed  string
}

// installName is the directory rec is recorded under: its alias, else its name.
func (rec recordedInstallName) installName() string {
	if rec.entry.Alias != "" {
		return rec.entry.Alias
	}
	return rec.entry.Name
}

var recordedInstallNames = []recordedInstallName{
	{name: "ore alias", kind: "ore", refused: true, entry: foundry.ArtifactEntry{Name: "evil", Alias: intoGit, Source: "github.com/example/evil-ore", Version: "1.0.0"}},
	{name: "ore name", kind: "ore", refused: true, entry: foundry.ArtifactEntry{Name: intoGit, Source: "github.com/example/evil-ore", Version: "1.0.0"}},
	{name: "ingot name", kind: "ingot", refused: true, entry: foundry.ArtifactEntry{Name: intoGit, Source: "github.com/example/evil-ingot", Version: "1.0.0"}},
	{name: "empty ore name", kind: "ore", refused: true, entry: foundry.ArtifactEntry{Source: "github.com/example/empty-ore", Version: "1.0.0"}},
	{name: "ore alias dot-dot", kind: "ore", refused: true, entry: foundry.ArtifactEntry{Name: "dotdot", Alias: "..", Source: "github.com/example/dotdot-ore", Version: "1.0.0"}},
	{name: "legacy ore alias", kind: "ore", entry: foundry.ArtifactEntry{Name: "legacy", Alias: "My-Status", Source: "github.com/example/legacy-ore", Version: "1.0.0"}, installed: ".ailloy/ores/My-Status/ore.yaml"},
	{name: "ingot name in one segment", kind: "ingot", entry: foundry.ArtifactEntry{Name: "Team-Preamble", Source: "github.com/example/kit", Version: "1.0.0"}, installed: ".ailloy/ingots/Team-Preamble/ingot.yaml"},
}

// seedRecordedInstall makes a temp project the working directory, with a
// .git directory, docs/a.md cast by recordedMoldKey, an ore status installed
// at .ailloy/ores/status, an ailloy.lock, and an installed.yaml recording the
// mold, status (a dependent of the mold) and rec's entry with dependents. It
// returns the project and every file in it with its content.
func seedRecordedInstall(t *testing.T, rec recordedInstallName, dependents []string) (string, map[string]string) {
	t.Helper()
	project := t.TempDir()
	t.Chdir(project)
	t.Setenv("HOME", t.TempDir())
	files := map[string]string{
		".git/HEAD":                    "ref: refs/heads/main\n",
		".ailloy/ores/status/ore.yaml": oreRepo("status")["ore.yaml"],
		"docs/a.md":                    "a\n",
		foundry.LockFileName:           "apiVersion: v1\nmolds: []\n",
	}
	if rec.installed != "" {
		files[rec.installed] = "name: " + rec.entry.Name + "\n"
	}
	writeMoldTree(t, project, files)
	sum := sha256.Sum256([]byte(files["docs/a.md"]))
	entry := rec.entry
	entry.Dependents = dependents
	im := &foundry.InstalledManifest{
		APIVersion: "v1",
		Molds: []foundry.InstalledEntry{{
			Name: "other", Source: recordedMoldKey, Version: "1.0.0",
			Files:      []string{"docs/a.md"},
			FileHashes: map[string]string{"docs/a.md": hex.EncodeToString(sum[:])},
		}},
		Ores: []foundry.ArtifactEntry{{Name: "status", Source: "github.com/example/status-ore", Version: "1.0.0", Dependents: []string{recordedMoldKey}}},
	}
	if rec.kind == "ingot" {
		im.Ingots = append(im.Ingots, entry)
	} else {
		im.Ores = append(im.Ores, entry)
	}
	if err := foundry.WriteInstalledManifest(filepath.Join(project, ".ailloy", "installed.yaml"), im); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(project, ".ailloy", "installed.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	files[".ailloy/installed.yaml"] = string(b)
	return project, files
}

func assertFilesAsSeeded(t *testing.T, project string, files map[string]string) {
	t.Helper()
	for p, want := range files {
		if b, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(p))); err != nil || string(b) != want {
			t.Errorf("%s = %q (err %v), want it as seeded", p, b, err)
		}
	}
}

func assertRemoved(t *testing.T, project string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Lstat(filepath.Join(project, filepath.FromSlash(p))); !os.IsNotExist(err) {
			t.Errorf("%s was not removed (lstat err %v)", p, err)
		}
	}
}

// checkRecordedRemoval checks a removal of rec: a refused one must fail,
// naming the entry and its install name, with every seeded file left as it
// was; any other must succeed and remove rec's install dir and the paths in
// removed, leaving .git as it was.
func checkRecordedRemoval(t *testing.T, rec recordedInstallName, err error, project string, files map[string]string, removed ...string) {
	t.Helper()
	if rec.refused {
		if err == nil || !strings.Contains(err.Error(), rec.entry.Source) || !strings.Contains(err.Error(), strconv.Quote(rec.installName())+" is not a valid install name") {
			t.Fatalf("err = %v, want it to refuse %s for recorded install name %q", err, rec.entry.Source, rec.installName())
		}
		assertFilesAsSeeded(t, project, files)
		return
	}
	if err != nil {
		t.Fatalf("removal: %v", err)
	}
	assertRemoved(t, project, append([]string{filepath.ToSlash(filepath.Dir(rec.installed))}, removed...)...)
	assertFilesAsSeeded(t, project, map[string]string{".git/HEAD": files[".git/HEAD"]})
}

// Given an installed.yaml whose artifacts are dependents of a mold that no
// longer declares them: an ore status and one recorded under an install name
// When recast prunes them
// Then a name that leaves .ailloy/<kind>s/ for .git is refused before
// anything is removed or the manifest is written; a name in one path
// segment, a legacy ore alias included, is pruned with status
func TestPruneRemovedDeps_RefusesRecordedNameOutsideInstallDir(t *testing.T) {
	for _, rec := range recordedInstallNames {
		t.Run(rec.name, func(t *testing.T) {
			project, files := seedRecordedInstall(t, rec, []string{recordedMoldKey})
			err := pruneRemovedDeps(filepath.Join(".ailloy", "installed.yaml"), recordedMoldKey, nil, false)
			checkRecordedRemoval(t, rec, err, project, files, ".ailloy/ores/status")
		})
	}
}

// Given an installed.yaml whose artifacts uninstalling a mold orphans: an ore
// status and one recorded under an install name
// When uninstall's cascade removes them
// Then a name that leaves .ailloy/<kind>s/ for .git is refused before
// anything is removed or the manifest or lock is written; a name in one path
// segment is removed with status
func TestCascadeUninstall_RefusesRecordedNameOutsideInstallDir(t *testing.T) {
	for _, rec := range recordedInstallNames {
		t.Run(rec.name, func(t *testing.T) {
			project, files := seedRecordedInstall(t, rec, []string{recordedMoldKey})
			err := cascadeUninstallArtifacts(filepath.Join(".ailloy", "installed.yaml"), recordedMoldKey, false)
			checkRecordedRemoval(t, rec, err, project, files, ".ailloy/ores/status")
		})
	}
}

// Given a project whose installed.yaml records a mold with its file
// docs/a.md and artifacts its uninstall orphans: an ore status and one
// recorded under an install name
// When uninstall removes the mold, or previews it with --dry-run
// Then a name that leaves .ailloy/<kind>s/ for .git is refused before
// anything is removed, the mold's file included; with a name in one path
// segment the mold's file and both artifacts are removed, and a dry run
// removes nothing
func TestUninstall_RefusesBeforeRemovingMoldFiles(t *testing.T) {
	for _, rec := range recordedInstallNames {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dry-run=%t", rec.name, dryRun), func(t *testing.T) {
				project, files := seedRecordedInstall(t, rec, []string{recordedMoldKey})
				uninstallDryRun = dryRun
				t.Cleanup(func() { uninstallDryRun = false })
				err := runUninstall(uninstallCmd, []string{recordedMoldKey})
				if dryRun && !rec.refused {
					if err != nil {
						t.Fatalf("uninstall --dry-run: %v", err)
					}
					assertFilesAsSeeded(t, project, files)
					return
				}
				checkRecordedRemoval(t, rec, err, project, files, ".ailloy/ores/status", "docs/a.md")
			})
		}
	}
}

// Given an installed.yaml recording, with no mold depending on it, an ore or
// ingot under an install name
// When ore remove or ingot remove is given that name
// Then a name that leaves .ailloy/<kind>s/ for .git is refused and nothing
// is removed; a name in one path segment is removed
func TestRemove_RefusesRecordedNameOutsideInstallDir(t *testing.T) {
	remove := map[string]func(args []string) error{
		"ore":   func(args []string) error { return runOreRemove(oreRemoveCmd, args) },
		"ingot": func(args []string) error { return runIngotRemove(ingotRemoveCmd, args) },
	}
	for _, rec := range recordedInstallNames {
		t.Run(rec.name, func(t *testing.T) {
			project, files := seedRecordedInstall(t, rec, nil)
			checkRecordedRemoval(t, rec, remove[rec.kind]([]string{rec.installName()}), project, files)
		})
	}
}

// Given install names that are not one path segment, and a legacy name that
// is
// When artifactInstallDir builds an ingot's or ore's directory from them, in
// project and in global scope
// Then it refuses each of the first with an install-name error and no path,
// so a caller that skips its own check still cannot reach outside
// .ailloy/<kind>s/, and returns the legacy name's directory there
func TestArtifactInstallDir_RefusesNameOutsideInstallDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, kind := range []string{"ingot", "ore"} {
		for _, global := range []bool{false, true} {
			root := filepath.Join(".ailloy", kind+"s")
			if global {
				root = filepath.Join(home, root)
			}
			for _, name := range []string{"", ".", "..", intoGit, intoGitHooks, `a\b`, "C:x"} {
				if dir, err := artifactInstallDir(kind, name, global); !errors.Is(err, mold.ErrInstallName) || dir != "" {
					t.Errorf("artifactInstallDir(%q, %q, %v) = %q, %v; want an install-name error", kind, name, global, dir, err)
				}
			}
			want := filepath.Join(root, "My-Status")
			if dir, err := artifactInstallDir(kind, "My-Status", global); err != nil || dir != want {
				t.Errorf("artifactInstallDir(%q, %q, %v) = %q, %v; want %q", kind, "My-Status", global, dir, err, want)
			}
		}
	}
}
