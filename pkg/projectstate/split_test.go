package projectstate

import (
	"path/filepath"
	"testing"
)

// Given no configuration, When the record paths are resolved, Then
// installed.yaml, the lock and persisted project flux stay in the project
// tree — they are what users commit — while rebuildable state goes out.
func TestRecordPaths_StayInProjectByDefault(t *testing.T) {
	_, project := isolate(t)

	if got, want := LockPath(), LegacyLockFileName; got != want {
		t.Errorf("LockPath() = %q, want %q", got, want)
	}
	if got, want := ManifestPath(), filepath.Join(".ailloy", "installed.yaml"); got != want {
		t.Errorf("ManifestPath() = %q, want %q", got, want)
	}
	if got, want := FluxDir(), filepath.Join(".ailloy", "flux"); got != want {
		t.Errorf("FluxDir() = %q, want %q", got, want)
	}
	if got, want := LockPathFor(project), filepath.Join(project, "ailloy.lock"); got != want {
		t.Errorf("LockPathFor = %q, want %q", got, want)
	}
	// Rebuildable state still leaves the tree.
	if real, _ := filepath.EvalSymlinks(project); filepath.Dir(Dir()) == real {
		t.Errorf("Dir() = %q should not sit in the project", Dir())
	}
}

// Given AILLOY_PROJECT_STATE=all, Then the record files move into the state
// dir too — the full out-of-tree layout, opt-in.
func TestRecordPaths_AllModeMovesRecordsOutOfTree(t *testing.T) {
	isolate(t)
	t.Setenv(EnvMode, string(ModeAll))

	if got, want := LockPath(), filepath.Join(Dir(), "ailloy.lock"); got != want {
		t.Errorf("LockPath() = %q, want %q", got, want)
	}
	if got, want := ManifestPath(), filepath.Join(Dir(), "installed.yaml"); got != want {
		t.Errorf("ManifestPath() = %q, want %q", got, want)
	}
	if got, want := FluxDir(), filepath.Join(Dir(), "flux"); got != want {
		t.Errorf("FluxDir() = %q, want %q", got, want)
	}
}

// Given AILLOY_PROJECT_STATE=all and record files that are still in the
// project, Then they resolve where they actually are. Turning the mode on
// must not orphan a committed lock before `ailloy state migrate` runs.
func TestRecordPaths_AllModePrefersUnmigratedInTreeFiles(t *testing.T) {
	_, project := isolate(t)
	t.Setenv(EnvMode, string(ModeAll))
	mustWrite(t, filepath.Join(project, "ailloy.lock"), "apiVersion: v1\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "installed.yaml"), "molds: []\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "flux", "m.yaml"), "a: 1\n")

	if got, want := LockPath(), "ailloy.lock"; got != want {
		t.Errorf("LockPath() = %q, want the in-tree %q", got, want)
	}
	if got, want := ManifestPath(), filepath.Join(".ailloy", "installed.yaml"); got != want {
		t.Errorf("ManifestPath() = %q, want the in-tree %q", got, want)
	}
	if got, want := FluxDir(), filepath.Join(".ailloy", "flux"); got != want {
		t.Errorf("FluxDir() = %q, want the in-tree %q", got, want)
	}
}

// Given a migrated record file and a stale in-tree copy, Then the state dir
// wins — migration is one-way.
func TestRecordPaths_AllModeUsesStateDirOnceMigrated(t *testing.T) {
	_, project := isolate(t)
	t.Setenv(EnvMode, string(ModeAll))
	mustWrite(t, filepath.Join(project, "ailloy.lock"), "stale\n")
	mustWrite(t, filepath.Join(Dir(), "ailloy.lock"), "current\n")

	if got, want := LockPath(), filepath.Join(Dir(), "ailloy.lock"); got != want {
		t.Errorf("LockPath() = %q, want %q", got, want)
	}
}

// Given an unset or bogus AILLOY_PROJECT_STATE, Then the mode is split and a
// bogus value is reported so the CLI can warn instead of silently ignoring a
// typo.
func TestCurrentMode(t *testing.T) {
	isolate(t)
	for _, tc := range []struct {
		env         string
		want        Mode
		wantInvalid bool
	}{
		{"", ModeSplit, false},
		{"split", ModeSplit, false},
		{"all", ModeAll, false},
		{"ALL", ModeAll, false},
		{" all ", ModeAll, false},
		{"everything", ModeSplit, true},
	} {
		t.Setenv(EnvMode, tc.env)
		if got := CurrentMode(); got != tc.want {
			t.Errorf("CurrentMode() with %q = %q, want %q", tc.env, got, tc.want)
		}
		if _, invalid := InvalidMode(); invalid != tc.wantInvalid {
			t.Errorf("InvalidMode() with %q = %v, want %v", tc.env, invalid, tc.wantInvalid)
		}
	}
}

// Given legacy in-project bookkeeping, When startup migration runs
// (includeRecords=false), Then only rebuildable state moves; the record files
// users commit are never touched.
func TestMigrate_StartupMovesOnlyRebuildableState(t *testing.T) {
	_, project := isolate(t)
	mustWrite(t, filepath.Join(project, ".ailloy", "installed.yaml"), "molds: []\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "state.yaml"), "blankDirs: []\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "flux", "m.yaml"), "a: 1\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "ingots", "i", "ingot.yaml"), "name: i\n")
	mustWrite(t, filepath.Join(project, "ailloy.lock"), "apiVersion: v1\n")

	res, err := Migrate(".", false, nil)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	wantMoved := map[string]bool{
		filepath.Join(".ailloy", "state.yaml"): true,
		filepath.Join(".ailloy", "ores"):       true,
		filepath.Join(".ailloy", "ingots"):     true,
	}
	if len(res.Moved) != len(wantMoved) {
		t.Fatalf("moved %v, want exactly %v", res.Moved, wantMoved)
	}
	for _, m := range res.Moved {
		if !wantMoved[m] {
			t.Errorf("moved %q, which is a record file and must stay put", m)
		}
	}
	for _, rel := range []string{"state.yaml", "ores/o/ore.yaml", "ingots/i/ingot.yaml"} {
		if !exists(filepath.Join(Dir(), rel)) {
			t.Errorf("%s not migrated into the state dir", rel)
		}
	}
	for _, rel := range []string{".ailloy/installed.yaml", ".ailloy/flux/m.yaml", "ailloy.lock"} {
		if !exists(filepath.Join(project, rel)) {
			t.Errorf("record file %s was moved out of the project", rel)
		}
	}
	if !exists(filepath.Join(project, ".ailloy")) {
		t.Error(".ailloy/ still holds record files and must not be removed")
	}
}

// Given legacy bookkeeping and an explicit records migration, Then the record
// files move too and the emptied .ailloy/ is cleaned up.
func TestMigrate_WithRecordsMovesEverything(t *testing.T) {
	_, project := isolate(t)
	mustWrite(t, filepath.Join(project, ".ailloy", "installed.yaml"), "molds: []\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "flux", "m.yaml"), "a: 1\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	mustWrite(t, filepath.Join(project, "ailloy.lock"), "apiVersion: v1\n")

	res, err := Migrate(".", true, nil)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(res.Moved) != 4 {
		t.Fatalf("moved %d items, want 4: %v", len(res.Moved), res.Moved)
	}
	for rel, body := range map[string]string{
		"installed.yaml":  "molds: []\n",
		"flux/m.yaml":     "a: 1\n",
		"ores/o/ore.yaml": "kind: ore\n",
		"ailloy.lock":     "apiVersion: v1\n",
	} {
		if got := mustRead(t, filepath.Join(Dir(), rel)); got != body {
			t.Errorf("%s = %q, want %q", rel, got, body)
		}
	}
	if exists(filepath.Join(project, ".ailloy")) {
		t.Error("empty legacy .ailloy/ dir should be removed")
	}
	if exists(filepath.Join(project, "ailloy.lock")) {
		t.Error("legacy ailloy.lock should be moved out of the project")
	}
}

// Given record files in the project, Then LegacyRecords names exactly the ones
// present, so the CLI can check them against git before moving anything.
func TestLegacyRecords(t *testing.T) {
	_, project := isolate(t)
	if got := LegacyRecords("."); len(got) != 0 {
		t.Errorf("LegacyRecords on a clean project = %v, want none", got)
	}
	mustWrite(t, filepath.Join(project, "ailloy.lock"), "x\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "installed.yaml"), "y\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")

	got := LegacyRecords(".")
	want := map[string]bool{filepath.Join(".ailloy", "installed.yaml"): true, "ailloy.lock": true}
	if len(got) != len(want) {
		t.Fatalf("LegacyRecords = %v, want %v", got, want)
	}
	for _, rel := range got {
		if !want[rel] {
			t.Errorf("LegacyRecords included %q", rel)
		}
	}
}

// Given the override points rebuildable state back at .ailloy/, Then nothing
// moves: every entry is already at its destination.
func TestMigrate_NoopWhenOverrideIsLegacyDir(t *testing.T) {
	_, project := isolate(t)
	t.Setenv(EnvDir, ".ailloy")
	mustWrite(t, filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	mustWrite(t, filepath.Join(project, "ailloy.lock"), "y\n")

	res, err := Migrate(".", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 {
		t.Errorf("moved %v, want nothing", res.Moved)
	}
	if !exists(filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml")) {
		t.Error("ores/ should stay at the override location")
	}
	if got := mustRead(t, filepath.Join(project, "ailloy.lock")); got != "y\n" {
		t.Errorf("lock disturbed: %q", got)
	}
}

// Given the home directory, Then ~/.ailloy and ~/ailloy.lock are GLOBAL state
// and are never migrated, records included.
func TestMigrate_NeverTouchesHome(t *testing.T) {
	home, _ := isolate(t)
	t.Chdir(home)
	mustWrite(t, filepath.Join(home, ".ailloy", "installed.yaml"), "global\n")
	mustWrite(t, filepath.Join(home, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	mustWrite(t, filepath.Join(home, "ailloy.lock"), "global\n")

	res, err := Migrate(".", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 {
		t.Fatalf("migrated global state: %v", res.Moved)
	}
	for _, rel := range []string{".ailloy/installed.yaml", ".ailloy/ores/o/ore.yaml", "ailloy.lock"} {
		if !exists(filepath.Join(home, rel)) {
			t.Errorf("global %s was moved", rel)
		}
	}
}

// Given a rebuildable entry that already exists at the destination, Then the
// legacy copy is left in place and reported as a conflict.
func TestMigrate_DoesNotClobber(t *testing.T) {
	_, project := isolate(t)
	mustWrite(t, filepath.Join(project, ".ailloy", "state.yaml"), "legacy\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "plugin.json"), "{}\n")
	mustWrite(t, filepath.Join(Dir(), "state.yaml"), "current\n")

	res, err := Migrate(".", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Conflicts) != 1 {
		t.Errorf("conflicts = %v, want 1", res.Conflicts)
	}
	if got := mustRead(t, filepath.Join(Dir(), "state.yaml")); got != "current\n" {
		t.Errorf("destination clobbered: %q", got)
	}
	if !exists(filepath.Join(project, ".ailloy", "state.yaml")) {
		t.Error("conflicting legacy file should be left in place")
	}
	if !exists(filepath.Join(project, ".ailloy", "plugin.json")) {
		t.Error("unknown files in .ailloy/ must be left alone")
	}
}

// Given nothing legacy, Then migration is a no-op and creates nothing.
func TestMigrate_NoopWhenClean(t *testing.T) {
	isolate(t)
	res, err := Migrate(".", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved)+len(res.Conflicts) != 0 {
		t.Errorf("unexpected result %+v", res)
	}
	if exists(Dir()) {
		t.Error("no-op migration must not create the state dir")
	}
}

// Given pending legacy entries, Then Pending names them so the CLI can check
// them against git before touching anything — and reports nothing on a clean
// project, so the common case costs no git subprocess.
func TestPending(t *testing.T) {
	_, project := isolate(t)
	if got := Pending(".", true); len(got) != 0 {
		t.Errorf("Pending on a clean project = %v, want none", got)
	}
	mustWrite(t, filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	mustWrite(t, filepath.Join(project, "ailloy.lock"), "x\n")

	if got, want := Pending(".", false), []string{filepath.Join(".ailloy", "ores")}; len(got) != 1 || got[0] != want[0] {
		t.Errorf("Pending(records=false) = %v, want %v", got, want)
	}
	if got := Pending(".", true); len(got) != 2 {
		t.Errorf("Pending(records=true) = %v, want both entries", got)
	}
}

// Given a legacy entry the caller asked to skip, Then it stays in the project
// and is reported as skipped rather than moved.
func TestMigrate_HonorsSkip(t *testing.T) {
	_, project := isolate(t)
	mustWrite(t, filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml"), "kind: ore\n")
	mustWrite(t, filepath.Join(project, ".ailloy", "state.yaml"), "blankDirs: []\n")

	res, err := Migrate(".", false, []string{filepath.Join(".ailloy", "ores")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 1 || res.Skipped[0] != filepath.Join(".ailloy", "ores") {
		t.Errorf("Skipped = %v, want [.ailloy/ores]", res.Skipped)
	}
	if !exists(filepath.Join(project, ".ailloy", "ores", "o", "ore.yaml")) {
		t.Error("skipped entry was moved")
	}
	if !exists(filepath.Join(Dir(), "state.yaml")) {
		t.Error("unskipped entry should still migrate")
	}
}
