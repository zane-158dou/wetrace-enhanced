package decrypt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// collectDBFiles returns the directory that the decrypted files are relative to, and the
// WeChat databases to decrypt.
//
// srcDir is expected to be a single WeChat account folder that contains db_storage.
// Folders named *_decrypted are plaintext snapshots written by other tools (for example
// an earlier WeTrace run); they are never treated as sources.
//
// When db_storage is missing, only top-level database files of srcDir are considered.
// The scan does not recurse into arbitrary subfolders: pointing the setting at a parent
// folder that holds several accounts fails with a clear error instead of silently mixing
// stale copies from other folders into the output.
func collectDBFiles(srcDir string) (string, []string, error) {
	storageDir := filepath.Join(srcDir, "db_storage")
	files, err := walkDBFiles(storageDir)
	if err != nil {
		return "", nil, err
	}
	if len(files) > 0 {
		return storageDir, files, nil
	}

	// Legacy layout: database files placed directly in srcDir.
	files, err = listTopLevelDBFiles(srcDir)
	if err != nil {
		return "", nil, err
	}
	if len(files) == 0 {
		return "", nil, fmt.Errorf("未找到 db_storage 目录或其中的数据库文件。请把微信数据目录设置为账号目录（包含 db_storage 的文件夹），不要指向包含多个账号的上级目录: %s", srcDir)
	}
	return srcDir, files, nil
}

// walkDBFiles returns the decryptable .db files under dir, skipping *_decrypted folders.
// A missing dir is not an error; it simply yields no files.
func walkDBFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) && path == dir {
				return nil
			}
			return err
		}
		if info.IsDir() {
			if path != dir && isDecryptedSnapshotDir(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if isDecryptableDBName(info.Name()) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// listTopLevelDBFiles returns decryptable .db files directly inside dir, without recursion.
func listTopLevelDBFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !isDecryptableDBName(entry.Name()) {
			continue
		}
		files = append(files, filepath.Join(dir, entry.Name()))
	}
	return files, nil
}

func isDecryptableDBName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".db") && !strings.Contains(lower, "fts")
}

func isDecryptedSnapshotDir(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), "_decrypted")
}
