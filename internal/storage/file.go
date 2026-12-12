package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	// maxFilenameBytes leaves room for suffixes and stays well below the 255-byte limit of common file systems.
	maxFilenameBytes  = 120
	maxExtensionBytes = 16
)

// SanitizeFilename turns a title into a lowercase, file-system-safe name.
// Unicode letters, digits and combining marks are kept; every other run of
// characters becomes a single dash.
func SanitizeFilename(filename string) string {
	if isCleanFilename(filename) {
		return filename
	}
	var out strings.Builder
	out.Grow(len(filename))
	pendingDash := false
	for _, r := range strings.ToLower(filename) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '.' {
			if pendingDash && out.Len() > 0 {
				out.WriteByte('-')
			}
			pendingDash = false
			out.WriteRune(r)
			continue
		}
		pendingDash = true
	}
	result := strings.Trim(out.String(), "-.")
	if result == "" {
		return "untitled"
	}
	result = truncateFilename(result)
	if isReservedWindowsName(result) {
		return "_" + result
	}
	return result
}

// isCleanFilename reports whether SanitizeFilename would return name unchanged,
// so already-clean names (the common case on repeated calls) skip all allocation.
func isCleanFilename(name string) bool {
	if name == "" || len(name) > maxFilenameBytes {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '.' || c == '-':
			if i == 0 || i == len(name)-1 || name[i-1] == '-' || (name[i-1] == '.' && c == '-') {
				return false
			}
		default:
			return false
		}
	}
	return !isReservedWindowsName(name)
}

// truncateFilename caps the byte length on a rune boundary and keeps a short extension.
func truncateFilename(name string) string {
	if len(name) <= maxFilenameBytes {
		return name
	}
	ext := ""
	if i := strings.LastIndexByte(name, '.'); i > 0 && len(name)-i <= maxExtensionBytes {
		ext = name[i:]
		name = name[:i]
	}
	limit := maxFilenameBytes - len(ext)
	for limit > 0 && !utf8.RuneStart(name[limit]) {
		limit--
	}
	name = strings.TrimRight(name[:limit], "-.")
	if name == "" {
		name = "untitled"
	}
	return name + ext
}

func isReservedWindowsName(name string) bool {
	base, _, _ := strings.Cut(name, ".")
	switch base {
	case "con", "prn", "aux", "nul":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "com") || strings.HasPrefix(base, "lpt")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}

const (
	dirPerm  os.FileMode = 0o755
	filePerm os.FileMode = 0o644
)

// destinationWriteMu serializes file replacements, avoiding Windows rename races without a per-path lock map.
var destinationWriteMu sync.Mutex

// WriteFile atomically replaces filePath with data, creating parent directories.
// Existing file permissions are preserved.
func WriteFile(filePath string, data []byte) error {
	return writeFileAtomic(filePath, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, true)
}

// WriteFileStream creates filePath from what write produces. The content goes to a temporary file in the same
// directory that replaces filePath only after write succeeded, so a failed download never leaves a partial file.
func WriteFileStream(filePath string, write func(io.Writer) error) error {
	return writeFileAtomic(filePath, write, false)
}

// FileSystem provides filesystem-backed file operations.
type FileSystem struct{}

// WriteFile atomically replaces filePath with data, creating parent directories.
func (FileSystem) WriteFile(filePath string, data []byte) error {
	return WriteFile(filePath, data)
}

// WriteFileStream creates filePath from the data produced by write.
func (FileSystem) WriteFileStream(filePath string, write func(io.Writer) error) error {
	return WriteFileStream(filePath, write)
}

// WriteJSONFile writes value to filePath as indented JSON.
func (FileSystem) WriteJSONFile(filePath string, value any) error {
	return WriteJSONFile(filePath, value)
}

// RemoveDir removes dirName below basePath.
func (FileSystem) RemoveDir(basePath, dirName string) error {
	return RemoveDir(basePath, dirName)
}

func writeFileAtomic(filePath string, write func(io.Writer) error, preserveMode bool) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return fmt.Errorf("create parent directory for %q: %w", filePath, err)
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %q: %w", filePath, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if err := write(tmp); err != nil {
		return fmt.Errorf("write %q: %w", filePath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary file for %q: %w", filePath, err)
	}
	destinationWriteMu.Lock()
	defer destinationWriteMu.Unlock()

	mode := filePerm
	if preserveMode {
		info, err := os.Stat(filePath)
		switch {
		case err == nil:
			mode = info.Mode().Perm()
		case !errors.Is(err, os.ErrNotExist):
			return fmt.Errorf("inspect permissions of %q: %w", filePath, err)
		}
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return fmt.Errorf("set permissions for %q: %w", filePath, err)
	}
	// Parallel pages can reference the same attachment destination. On Windows,
	// simultaneous replacement (or a buffered writer's open handle) prevents rename.
	if err := os.Rename(tmp.Name(), filePath); err != nil {
		return fmt.Errorf("replace %q: %w", filePath, err)
	}
	committed = true
	return nil
}

// WriteJSONFile writes value to filePath as indented JSON.
func WriteJSONFile(filePath string, value any) error {
	return WriteFileStream(filePath, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(value); err != nil {
			return fmt.Errorf("encode JSON: %w", err)
		}
		return nil
	})
}

// RemoveDir removes dirName below basePath.
func RemoveDir(basePath string, dirName string) error {
	dirPath := filepath.Join(basePath, dirName)
	if err := os.RemoveAll(dirPath); err != nil {
		return fmt.Errorf("remove directory %q: %w", dirPath, err)
	}
	return nil
}
