package web

import (
	"os"
	"path/filepath"
	"testing"
)

func writeMelonAppConfig(t *testing.T, dir string) string {
	t.Helper()

	path := filepath.Join(dir, "melon_app.toml")
	if err := os.WriteFile(path, []byte("app_name = \"found\"\n"), 0o600); err != nil {
		t.Fatalf("write config file %q: %v", path, err)
	}
	return path
}

func resolvedPath(t *testing.T, path string) string {
	t.Helper()

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolve path %q: %v", path, err)
	}
	return resolved
}

func onlineAppName(t *testing.T) string {
	t.Helper()

	online := ApplicationConfig.Online()
	if online == nil {
		return ""
	}
	name, st := online.GetString("app_name")
	if !st.Ok() {
		t.Fatalf("GetString(app_name) failed: %v", st)
	}
	return name
}

func TestFindAppConfigDefaultSearchPath(t *testing.T) {
	dir := t.TempDir()
	want := resolvedPath(t, writeMelonAppConfig(t, dir))

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})

	before := AppConfigPath
	onlineBefore := onlineAppName(t)

	paths, st := FindAppConfig()
	if !st.Ok() {
		t.Fatalf("FindAppConfig() status = %v", st)
	}
	if len(paths) != 1 {
		t.Fatalf("FindAppConfig() returned %d paths, want 1", len(paths))
	}
	if got := resolvedPath(t, paths[0]); got != want {
		t.Fatalf("FindAppConfig() path = %q, want %q", got, want)
	}
	if AppConfigPath != before {
		t.Fatalf("AppConfigPath = %q, want unchanged %q", AppConfigPath, before)
	}
	if onlineAppName(t) != onlineBefore {
		t.Fatal("FindAppConfig loaded online configuration")
	}
}

func TestFindAppConfigCustomSearchPath(t *testing.T) {
	dir := t.TempDir()
	want := resolvedPath(t, writeMelonAppConfig(t, dir))

	before := AppConfigPath
	onlineBefore := onlineAppName(t)

	paths, st := FindAppConfig(dir)
	if !st.Ok() {
		t.Fatalf("FindAppConfig() status = %v", st)
	}
	if len(paths) != 1 {
		t.Fatalf("FindAppConfig() returned %d paths, want 1", len(paths))
	}
	if got := resolvedPath(t, paths[0]); got != want {
		t.Fatalf("FindAppConfig() path = %q, want %q", got, want)
	}
	if AppConfigPath != before {
		t.Fatalf("AppConfigPath = %q, want unchanged %q", AppConfigPath, before)
	}
	if onlineAppName(t) != onlineBefore {
		t.Fatal("FindAppConfig loaded online configuration")
	}
}

func TestFindAppConfigNotFound(t *testing.T) {
	dir := t.TempDir()

	paths, st := FindAppConfig(dir)
	if st.Ok() {
		t.Fatal("FindAppConfig() expected a non-OK status")
	}
	if !st.IsNotFoundError() {
		t.Fatalf("FindAppConfig() status = %v, want NotFound", st)
	}
	if len(paths) != 0 {
		t.Fatalf("FindAppConfig() returned %d paths, want 0", len(paths))
	}
}

func TestFindAppConfigMultipleMatches(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	writeMelonAppConfig(t, dir1)
	writeMelonAppConfig(t, dir2)

	before := AppConfigPath

	paths, st := FindAppConfig(dir1, dir2)
	if st.Ok() {
		t.Fatal("FindAppConfig() expected a non-OK status for multiple matches")
	}
	if !st.IsOutOfRangeError() {
		t.Fatalf("FindAppConfig() status = %v, want OutOfRange", st)
	}
	if len(paths) != 2 {
		t.Fatalf("FindAppConfig() returned %d paths, want 2", len(paths))
	}
	if AppConfigPath != before {
		t.Fatalf("AppConfigPath = %q, want unchanged %q", AppConfigPath, before)
	}
}
