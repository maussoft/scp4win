package demo

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mevdschee/scp4win/internal/app"
	"github.com/mevdschee/scp4win/internal/config"
	"github.com/mevdschee/scp4win/internal/remote"
)

var bg = context.Background()

func start(t *testing.T) *Demo {
	t.Helper()
	d, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

// open connects like the window does: with the profile's transfer list in
// the demo's settings folder.
func open(t *testing.T, d *Demo, p config.Profile) *app.App {
	t.Helper()
	a, err := app.Open(bg, d.RemoteConfig(p), p.TransferLogFile(d.Dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}

func list(t *testing.T, a *app.App, dir string) []remote.Entry {
	t.Helper()
	entries, err := a.List(bg, dir)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func names(entries []remote.Entry) []string {
	var n []string
	for _, e := range entries {
		n = append(n, e.Name)
	}
	return n
}

// TestSampleCloud checks that every sample connection opens at startup
// without a question, lists its files and shows their status.
func TestSampleCloud(t *testing.T) {
	d := start(t)
	if last, ok := d.Config.Last(); !ok || last.ID != connections[0].profile.ID {
		t.Fatalf("last connection = %+v, %v", last, ok)
	}
	for _, c := range connections {
		a := open(t, d, c.profile)
		want := map[string]app.FileStatus{}
		files := 0
		var walk func(dir string)
		walk = func(dir string) {
			entries := list(t, a, dir)
			if len(entries) == 0 {
				t.Errorf("%s: /%s is empty", c.profile.Name, dir)
			}
			for path, st := range a.Status(bg, entries) {
				want[path] = st
			}
			for _, e := range entries {
				if e.ModTime.IsZero() {
					t.Errorf("%s: /%s has no modification time", c.profile.Name, e.Path)
				}
				if e.IsDir {
					walk(e.Path)
				} else {
					files++
				}
			}
		}
		walk("")
		if files != len(c.files) {
			t.Errorf("%s: %d files listed, want %d", c.profile.Name, files, len(c.files))
		}
		for _, s := range c.files {
			got := want[s.path]
			switch s.status {
			case untouched:
				if got != app.StatusUnknown {
					t.Errorf("%s: status of %s = %v, want none", c.profile.Name, s.path, got)
				}
			case uploaded, downloaded:
				if got != app.StatusUpToDate {
					t.Errorf("%s: status of %s = %v, want up to date", c.profile.Name, s.path, got)
				}
			case changed:
				if got != app.StatusChanged {
					t.Errorf("%s: status of %s = %v, want changed", c.profile.Name, s.path, got)
				}
			}
		}
	}
}

// TestOperations runs what the window can do against the sample cloud.
func TestOperations(t *testing.T) {
	d := start(t)
	a := open(t, d, connections[0].profile)
	local := t.TempDir()

	// Download a sample file with content, and one without (zeros).
	s := a.Download(bg, []string{"Meeting notes.txt", "Household budget.xlsx"}, local, nil, nil)
	if s.Done != 2 || len(s.Errors) > 0 {
		t.Fatalf("download: %v %v", s, s.Errors)
	}
	notes, err := os.ReadFile(filepath.Join(local, "Meeting notes.txt"))
	if err != nil || len(notes) == 0 || string(notes[:13]) != "Meeting notes" {
		t.Fatalf("notes = %q, %v", notes, err)
	}
	budget, err := os.ReadFile(filepath.Join(local, "Household budget.xlsx"))
	if err != nil || len(budget) != 49_203 || slices.Max(budget) != 0 {
		t.Fatalf("budget: %d bytes, %v", len(budget), err)
	}

	// Upload a new file, then a changed version of it.
	file := filepath.Join(local, "New.txt")
	for _, content := range []string{"one", "two, longer"} {
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if s := a.Upload(bg, []string{file}, "Documents", nil, nil); s.Done != 1 || len(s.Errors) > 0 {
			t.Fatalf("upload %q: %v %v", content, s, s.Errors)
		}
	}
	// A file that changed on the server is not replaced without asking.
	plans := filepath.Join(local, "Holiday plans.docx")
	if err := os.WriteFile(plans, []byte("plans"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := a.Upload(bg, []string{plans}, "", nil, nil); s.Skipped != 1 {
		t.Fatalf("upload over a changed file: %v %v", s, s.Errors)
	}

	if !a.CanCopy(bg) {
		t.Fatal("no server-side copy")
	}
	entries := list(t, a, "Documents")
	i := slices.IndexFunc(entries, func(e remote.Entry) bool { return e.Name == "New.txt" })
	if i < 0 || entries[i].Size != int64(len("two, longer")) {
		t.Fatalf("Documents = %v", names(entries))
	}
	if s := a.Copy(bg, entries[i:i+1], "Documents", nil); s.Done != 1 || len(s.Errors) > 0 {
		t.Fatalf("copy: %v %v", s, s.Errors)
	}
	if _, err := a.Rename(bg, "Documents/New.txt", "Renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := a.Move(bg, "Documents/Renamed.txt", "Projects/Website/Renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := a.Delete(bg, []string{"Documents/New - Copy.txt", "Music"}, nil); err != nil {
		t.Fatal(err)
	}

	back := filepath.Join(local, "back")
	if s := a.Download(bg, []string{"Projects/Website/Renamed.txt"}, back, nil, nil); s.Done != 1 {
		t.Fatalf("download: %v %v", s, s.Errors)
	}
	if got, _ := os.ReadFile(filepath.Join(back, "Renamed.txt")); string(got) != "two, longer" {
		t.Fatalf("content after upload, rename and move = %q", got)
	}
	if got := names(list(t, a, "")); slices.Contains(got, "Music") || !slices.Contains(got, "Documents") {
		t.Fatalf("root = %v", got)
	}
	if got := names(list(t, a, "Documents")); slices.Contains(got, "New.txt") || slices.Contains(got, "New - Copy.txt") {
		t.Fatalf("Documents = %v", got)
	}
}

// TestClose checks that nothing is left behind.
func TestClose(t *testing.T) {
	d, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := os.Stat(d.Dir); !os.IsNotExist(err) {
		t.Fatalf("settings folder still there: %v", err)
	}
}
