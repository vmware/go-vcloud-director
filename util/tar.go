// © Broadcom. All Rights Reserved.
// The term "Broadcom" refers to Broadcom Inc. and/or its subsidiaries.
// SPDX-License-Identifier: Apache-2.0

package util

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const TmpDirPrefix = "govcd"

// Unpack extracts files to system tmp dir with name govcd+random number. Created folder with files isn't deleted.
// Returns extracted files paths in array and path where folder with files created.
func Unpack(tarFile string) ([]string, string, error) {

	var filePaths []string
	var dst string

	reader, err := os.Open(filepath.Clean(tarFile))
	if err != nil {
		return filePaths, dst, err
	}
	defer func() {
		if err := reader.Close(); err != nil {
			Logger.Printf("Error closing file: %s\n", err)
		}
	}()

	tarReader := tar.NewReader(reader)

	dst, err = os.MkdirTemp("", TmpDirPrefix)
	if err != nil {
		return filePaths, dst, err
	}

	var expectedFileSize int64 = -1

	for {
		header, err := tarReader.Next()

		switch {

		// if no more files are found return
		case err == io.EOF:
			return filePaths, dst, nil

			// return any other error
		case err != nil:
			return filePaths, dst, err

			// if the header is nil, just skip it (not sure how this happens)
		case header == nil:
			continue

		case header != nil:
			expectedFileSize = header.Size
		}

		// the target location where the dir/newFile should be created
		target := filepath.Join(dst, sanitizedName(header.Name))
		if !isPathInside(dst, target) {
			return filePaths, dst, fmt.Errorf("tar entry %q resolves outside of the extraction directory", header.Name)
		}
		Logger.Printf("[TRACE] extracting newFile: %s \n", target)

		// check the newFile type
		switch header.Typeflag {

		// if its a dir and it doesn't exist create it
		case tar.TypeDir:
			if _, err := os.Stat(target); err != nil {
				if err := os.MkdirAll(target, 0750); err != nil {
					return filePaths, dst, err
				}
			}

		// symlinks are never needed to unpack OVA/OVF content and are a known vector for writing
		// outside of the extraction directory, therefore they are rejected
		case tar.TypeSymlink, tar.TypeLink:
			return filePaths, dst, fmt.Errorf("tar entry %q is a link, which is not supported", header.Name)

			// if it's a newFile create it
		case tar.TypeReg:
			newFile, err := os.OpenFile(filepath.Clean(target), os.O_CREATE|os.O_RDWR, os.FileMode(header.Mode).Perm())
			if err != nil {
				return filePaths, dst, err
			}

			// copy over contents
			for {
				_, err := io.CopyN(newFile, tarReader, 1024)
				if err != nil {
					if errors.Is(err, io.EOF) {
						break
					}
					return filePaths, dst, err
				}
			}

			filePaths = append(filePaths, newFile.Name())

			if err := isExtractedFileValid(newFile, expectedFileSize); err != nil {
				errClose := newFile.Close()
				if errClose != nil {
					Logger.Printf("[DEBUG - Unpack] error closing newFile: %s", errClose)
				}
				return filePaths, dst, err
			}

			// manually close here after each newFile operation; deferring would cause each newFile close
			// to wait until all operations have completed.
			errClose := newFile.Close()
			if errClose != nil {
				Logger.Printf("[DEBUG - Unpack] error closing newFile: %s", errClose)
			}
		}
	}
}

func isExtractedFileValid(file *os.File, expectedFileSize int64) error {
	if fInfo, err := file.Stat(); err == nil {
		Logger.Printf("[TRACE] isExtractedFileValid: created file size %#v, size from header %#v.\n", fInfo.Size(), expectedFileSize)
		if fInfo.Size() != expectedFileSize && expectedFileSize != -1 {
			return errors.New("extracted file didn't match defined file size")
		}
	}
	return nil
}

// isPathInside returns true if path, once cleaned, is dir itself or located below it
func isPathInside(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func sanitizedName(filename string) string {
	if len(filename) > 1 && filename[1] == ':' {
		filename = filename[2:]
	}
	filename = strings.TrimLeft(filename, "\\/.")
	filename = strings.TrimLeft(filename, "./")
	filename = strings.Replace(filename, "../../", "../", -1)
	return strings.Replace(filename, "..\\", "", -1)
}

// GetFileContentType returns the real file type
func GetFileContentType(file string) (string, error) { // Open File
	f, err := os.Open(filepath.Clean(file))
	if err != nil {
		return "", err
	}
	defer func() {
		if err := f.Close(); err != nil {
			Logger.Printf("Error closing file: %s\n", err)
		}
	}()
	// Only the first 512 bytes are used to sniff the content type.
	buffer := make([]byte, 512)

	_, err = f.Read(buffer)
	if err != nil {
		return "", err
	}

	// Use the net/http package's handy DectectContentType function. Always returns a valid
	// content-type by returning "application/octet-stream" if no others seemed to match.
	contentType := http.DetectContentType(buffer)

	return contentType, nil
}
