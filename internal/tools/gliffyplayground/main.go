package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/c4rth/conf2md/internal/gliffy"
	"github.com/c4rth/conf2md/internal/storage"
)

var fixtureFiles = []string{
	"test_1.gliffy",
	"test_2.gliffy",
	"test_3.gliffy",
	"test_4.gliffy",
	"test_6.gliffy",
	"test_7.gliffy",
	"test_8.gliffy",
	"test_9.gliffy",
	"test_10.gliffy",
	"test_11.gliffy",
	"test_v2_1.gliffy",
}

func main() {
	fixtureDir := flag.String("dir", "", "directory containing Gliffy fixture files")
	flag.Parse()

	if *fixtureDir == "" {
		fmt.Fprintln(os.Stderr, "fixture directory is required")
		os.Exit(2)
	}
	if err := convertFixtures(*fixtureDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func convertFixtures(fixtureDir string) error {
	for _, file := range fixtureFiles {
		inputPath := filepath.Join(fixtureDir, file)
		data, err := os.ReadFile(inputPath)
		if err != nil {
			return fmt.Errorf("read Gliffy fixture %q: %w", inputPath, err)
		}
		result, err := gliffy.Convert(data)
		if err != nil {
			return fmt.Errorf("convert Gliffy fixture %q: %w", inputPath, err)
		}
		for _, warning := range result.Warnings {
			fmt.Fprintf(os.Stderr, "%s: conversion warning: %s\n", file, warning)
		}

		outputPath := filepath.Join(fixtureDir, "drawio", file+"_converted.drawio")
		if err := storage.WriteFile(outputPath, result.XML); err != nil {
			return fmt.Errorf("write Draw.io file %q: %w", outputPath, err)
		}
		fmt.Printf("converted diagram written to %s\n", outputPath)
	}
	return nil
}
