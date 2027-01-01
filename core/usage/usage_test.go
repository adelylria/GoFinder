package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T, path string, now *time.Time) *Store {
	t.Helper()
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return *now }
	return s
}

func record(t *testing.T, s *Store, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if err := s.Record(id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecordIsSavedAndRanked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nueva", "usage.json")
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	record(t, newStore(t, path, &now), "code", "code", "chrome")

	s := newStore(t, path, &now)
	if code, chrome := s.Score("code"), s.Score("chrome"); code <= chrome || chrome <= 0 {
		t.Errorf("scores: code=%v chrome=%v, want code > chrome > 0", code, chrome)
	}
	if got := s.Score("nunca"); got != 0 {
		t.Errorf("Score(nunca) = %v, want 0", got)
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp")); len(files) != 0 {
		t.Errorf("temporary files left behind: %v", files)
	}
}

func TestOldUsesLoseValueAndAreForgotten(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	s := newStore(t, filepath.Join(t.TempDir(), "usage.json"), &now)
	record(t, s, "antes", "antes", "antes")

	now = now.Add(4 * halfLife)
	record(t, s, "ahora")
	if old, recent := s.Score("antes"), s.Score("ahora"); old >= recent {
		t.Errorf("scores: antes=%v ahora=%v, want the recent one first", old, recent)
	}

	now = now.Add(12 * halfLife)
	record(t, s, "ahora")
	if _, ok := s.entries["antes"]; ok {
		t.Error("a program not used for over a year should be forgotten")
	}
}

func TestLoadDamagedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err == nil {
		t.Error("want an error for a damaged file")
	}
	if err := s.Record("code"); err != nil {
		t.Errorf("the store should still work: %v", err)
	}
}
