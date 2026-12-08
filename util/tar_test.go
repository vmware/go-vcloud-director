// © Broadcom. All Rights Reserved.
// The term "Broadcom" refers to Broadcom Inc. and/or its subsidiaries.
// SPDX-License-Identifier: Apache-2.0

package util

import (
	"archive/tar"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestTar(t *testing.T, headers []*tar.Header, content string) string {
	file := filepath.Join(t.TempDir(), "test.tar")
	f, err := os.Create(filepath.Clean(file))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tw := tar.NewWriter(f)
	for _, h := range headers {
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(content))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestUnpackRejectsEscapes(t *testing.T) {
	tests := map[string][]*tar.Header{
		"traversal":        {{Name: "a/../../../evil.txt", Typeflag: tar.TypeReg, Mode: 0600}},
		"symlink absolute": {{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc"}},
		"symlink relative": {{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "../../.."}},
		"symlink inside":   {{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "file.txt"}},
		"hard link":        {{Name: "link", Typeflag: tar.TypeLink, Linkname: "file.txt"}},
	}
	for name, headers := range tests {
		t.Run(name, func(t *testing.T) {
			_, dst, err := Unpack(writeTestTar(t, headers, "x"))
			if dst != "" {
				defer os.RemoveAll(dst)
			}
			if err == nil {
				t.Fatal("expected an error, got none")
			}
		})
	}
}

func TestUnpackValid(t *testing.T) {
	file := writeTestTar(t, []*tar.Header{
		{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0750},
		{Name: "dir/file.txt", Typeflag: tar.TypeReg, Mode: 0600},
	}, "hello")
	paths, dst, err := Unpack(file)
	defer os.RemoveAll(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || !strings.HasPrefix(paths[0], dst+string(os.PathSeparator)) {
		t.Fatalf("unexpected extracted paths: %v", paths)
	}
}

// Tests function sanitizedName providing bad paths and expects them be cleaned.
// Possible security issue https://github.com/vmware/pyvcloud/pull/268
func TestSanitizedName(t *testing.T) {
	tables := []struct {
		badPath  string
		goodPath string
	}{
		{"\\..\\1.txt", "1.txt"},
		{"///foo/bar", "foo/bar"},
		{"C:/loo/bar2", "loo/bar2"},
		{"C:\\loo\\bar2", "loo\\bar2"},
		{"../../foo../../ba..r", "foo../ba..r"},
		{"../my.file", "my.file"},
	}
	for _, table := range tables {
		fixedPath := sanitizedName(table.badPath)
		if fixedPath != table.goodPath {
			t.Errorf("expected and fixedPath didn't match - %s : %s", table.goodPath, fixedPath)
		}
	}
}
