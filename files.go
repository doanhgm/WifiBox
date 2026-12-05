package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type sharedFile struct {
	Name     string
	Size     string
	Modified time.Time
	Media    string
}

func (app *transferApp) files() ([]sharedFile, error) {
	directory, err := app.storage.Open(".")
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var files []sharedFile
	for _, entry := range entries {
		name := entry.Name()
		if !isShareName(name) || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() {
			files = append(files, sharedFile{name, fileSize(info.Size()), info.ModTime(), mediaTypes[strings.ToLower(filepath.Ext(name))]})
		}
	}
	slices.SortFunc(files, func(a, b sharedFile) int {
		if byDate := b.Modified.Compare(a.Modified); byDate != 0 {
			return byDate
		}
		return strings.Compare(a.Name, b.Name)
	})
	return files, nil
}

func isShareName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\:") &&
		filepath.IsLocal(name) && filepath.Base(name) == name
}

func uploadName(raw string) string {
	name := filepath.Base(strings.ReplaceAll(raw, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		name = "Tep"
	}
	ext := filepath.Ext(name)
	if len(ext) > 32 {
		ext = ""
	}
	base := strings.TrimSuffix(name, ext)
	for len(base)+len(ext) > 220 {
		_, size := utf8.DecodeLastRuneInString(base)
		base = base[:len(base)-size]
	}
	name = base + ext
	if !filepath.IsLocal(name) {
		name = "_" + name
	}
	return name
}

func fileSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size) / 1024
	for _, unit := range []string{"KB", "MB", "GB"} {
		if value < 1024 || unit == "GB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024
	}
	return fmt.Sprintf("%d B", size)
}

func (app *transferApp) saveFile(source io.Reader, name string) error {
	temp := ".incoming-" + randomSecret()
	file, err := app.storage.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer app.storage.Remove(temp)
	_, copyErr := io.Copy(file, source)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}

	// Files only become visible when complete. Keep prior files with the same name.
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for attempt := 0; attempt < 1000; attempt++ {
		target := name
		if attempt > 0 {
			target = fmt.Sprintf("%s (%d)%s", stem, attempt+1, ext)
		}
		if err := publishFile(app.storage, temp, target); errors.Is(err, fs.ErrExist) {
			continue
		} else {
			return err
		}
	}
	return errors.New("quá nhiều tệp trùng tên")
}

func publishFile(storage *os.Root, temp, target string) error {
	// FileStore.kt uses the same reservation when copying a file from the phone.
	// Android allows renaming within app storage but can deny hard links.
	claim := ".reserve-" + target
	file, err := storage.OpenFile(claim, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer storage.Remove(claim)
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := storage.Lstat(target); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return storage.Rename(temp, target)
}

var mediaTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".webp": "image/webp", ".gif": "image/gif",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".wav": "audio/wav",
	".ogg": "audio/ogg", ".flac": "audio/flac",
}
