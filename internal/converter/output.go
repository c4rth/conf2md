package converter

import "conf2md/internal/storage"

type filesystemOutputWriter struct{}

func (filesystemOutputWriter) WriteFile(path string, data []byte) error {
	return storage.WriteFile(path, data)
}

func (filesystemOutputWriter) WriteJSONFile(path string, value any) error {
	return storage.WriteJSONFile(path, value)
}
