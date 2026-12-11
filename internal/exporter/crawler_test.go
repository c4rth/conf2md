package exporter

import "github.com/c4rth/conf2md/internal/storage"

func newTestCrawler(source PageSource, options ExportOptions) *crawler {
	return newCrawlerWithOutput(source, options, storage.FileSystem{})
}
