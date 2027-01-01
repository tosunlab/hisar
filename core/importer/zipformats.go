package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"path"
	"strings"
)

// maxZipEntrySize bounds one file read out of an export ZIP, so a small archive cannot expand into gigabytes.
const maxZipEntrySize = 64 << 20

// detectZipFormat tells a 1Password .1pux, a Proton Pass export and a Dashlane CSV export apart by the files they hold.
// Anything else is read as a .1pux, whose errors say what is missing.
func detectZipFormat(content []byte) string {
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return FormatOnePasswordExport
	}
	format := FormatOnePasswordExport
	for _, file := range archive.File {
		switch name := path.Base(file.Name); {
		case file.Name == "export.data":
			return FormatOnePasswordExport
		case name == "data.json" || name == "data.pgp":
			format = FormatProtonPass
		case dashlaneFileKinds[strings.ToLower(name)] != "" && format == FormatOnePasswordExport:
			format = FormatDashlaneCSV
		}
	}
	return format
}

// readZipEntry reads one file of an export ZIP, at most maxZipEntrySize bytes.
func readZipEntry(file *zip.File, damaged error) ([]byte, error) {
	if file.UncompressedSize64 > maxZipEntrySize {
		return nil, errors.New("a file in this export is larger than 64 MB; export fewer items at a time")
	}
	reader, err := file.Open()
	if err != nil {
		return nil, damaged
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxZipEntrySize+1))
	if err != nil || len(data) > maxZipEntrySize {
		clear(data)
		return nil, damaged
	}
	return data, nil
}
