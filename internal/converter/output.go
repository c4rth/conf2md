package converter

import (
	"io"

	"conf2md/internal/storage"
)

type filesystemOutputWriter struct{}

// WriteFileStream writes the content produced by write to path atomically.
func (filesystemOutputWriter) WriteFileStream(path string, write func(io.Writer) error) error {
	return storage.WriteFileStream(path, write)
}

// WriteFile writes data to path.
func (filesystemOutputWriter) WriteFile(path string, data []byte) error {
	return storage.WriteFile(path, data)
}

// WriteJSONFile writes value to path as JSON.
func (filesystemOutputWriter) WriteJSONFile(path string, value any) error {
	return storage.WriteJSONFile(path, value)
}

// ReadFile returns the content of path.
func (filesystemOutputWriter) ReadFile(path string) ([]byte, error) {
	return storage.ReadFile(path)
}

// RemoveDir removes dirName below basePath.
func (filesystemOutputWriter) RemoveDir(basePath, dirName string) error {
	return storage.RemoveDir(basePath, dirName)
}
