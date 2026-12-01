package decrypt

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func writePlaceholder(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("placeholder"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func relativeList(t *testing.T, base string, files []string) []string {
	t.Helper()
	out := make([]string, 0, len(files))
	for _, f := range files {
		rel, err := filepath.Rel(base, f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, filepath.ToSlash(rel))
	}
	sort.Strings(out)
	return out
}

func assertList(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("file list mismatch\n got: %q\nwant: %q", got, want)
	}
}

func TestCollectDBFilesUsesAccountStorageOnly(t *testing.T) {
	acct := t.TempDir()
	writePlaceholder(t, filepath.Join(acct, "db_storage", "session", "session.db"))
	writePlaceholder(t, filepath.Join(acct, "db_storage", "message", "message_0.db"))
	writePlaceholder(t, filepath.Join(acct, "db_storage", "message", "message_fts.db"))
	// A plaintext snapshot beside db_storage must never be used as a source.
	writePlaceholder(t, filepath.Join(acct, "db_storage_decrypted", "session", "session.db"))

	dir, files, err := collectDBFiles(acct)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dir != filepath.Join(acct, "db_storage") {
		t.Fatalf("relative base = %q, want the db_storage folder", dir)
	}
	assertList(t, relativeList(t, dir, files), []string{"message/message_0.db", "session/session.db"})
}

func TestCollectDBFilesSkipsDecryptedSnapshotFoldersInsideStorage(t *testing.T) {
	acct := t.TempDir()
	writePlaceholder(t, filepath.Join(acct, "db_storage", "session", "session.db"))
	writePlaceholder(t, filepath.Join(acct, "db_storage", "old_decrypted", "session", "session.db"))

	dir, files, err := collectDBFiles(acct)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertList(t, relativeList(t, dir, files), []string{"session/session.db"})
}

func TestCollectDBFilesRejectsParentFolderWithoutRecursing(t *testing.T) {
	root := t.TempDir()
	// Several accounts side by side, as in a parent folder of WeChat data.
	writePlaceholder(t, filepath.Join(root, "wxid_a", "db_storage", "session", "session.db"))
	writePlaceholder(t, filepath.Join(root, "all_users", "login", "key_info.db"))

	_, files, err := collectDBFiles(root)
	if err == nil {
		t.Fatal("expected an error for a parent folder without db_storage")
	}
	if !strings.Contains(err.Error(), "未找到 db_storage") {
		t.Fatalf("error should explain the expected folder, got: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("no files should be collected from a parent folder, got %q", files)
	}
}

func TestCollectDBFilesLegacyTopLevelLayout(t *testing.T) {
	root := t.TempDir()
	writePlaceholder(t, filepath.Join(root, "contact.db"))
	writePlaceholder(t, filepath.Join(root, "nested", "ignored.db"))

	dir, files, err := collectDBFiles(root)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dir != root {
		t.Fatalf("relative base = %q, want %q", dir, root)
	}
	assertList(t, relativeList(t, dir, files), []string{"contact.db"})
}

func TestCollectDBFilesEmptyStorageAndNoTopLevelFilesFails(t *testing.T) {
	acct := t.TempDir()
	if err := os.MkdirAll(filepath.Join(acct, "db_storage"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, files, err := collectDBFiles(acct); err == nil || len(files) != 0 {
		t.Fatalf("expected an error and no files, got err=%v files=%q", err, files)
	}
}
