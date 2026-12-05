package main

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testApp(t *testing.T) *transferApp {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	app, err := newApp(root, 8787, []string{"192.168.1.2"})
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func request(app *transferApp, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://192.168.1.2:8787"+path, body)
	req.RemoteAddr = "192.168.1.8:12345"
	req.Header.Set("Content-Type", contentType)
	res := httptest.NewRecorder()
	app.ServeHTTP(res, req)
	return res
}

func TestDirectAddressTransfer(t *testing.T) {
	app := testApp(t)
	landing := request(app, "GET", "/", nil, "")
	if landing.Code != http.StatusOK || !strings.Contains(landing.Body.String(), "Gửi vào WiFiBox") ||
		strings.Contains(landing.Body.String(), `name="pin"`) || len(landing.Result().Cookies()) != 0 {
		t.Fatalf("direct address did not open the transfer page: %d", landing.Code)
	}
	badUpload, contentType := createUpload(t, "missing-form-token", "unexpected.txt", nil, true)
	if response := request(app, "POST", "/upload", badUpload, contentType); response.Code != http.StatusForbidden {
		t.Fatalf("upload without a valid form token returned %d", response.Code)
	}

	name := "Ảnh Cầu Giấy.png"
	data := []byte{1, 2, 3, 4, 5}
	for i := 0; i < 2; i++ {
		upload, contentType := createUpload(t, app.formToken, name, data, true)
		response := request(app, "POST", "/upload", upload, contentType)
		if response.Code != 303 {
			t.Fatalf("upload returned %d: %s", response.Code, response.Body.String())
		}
	}
	listing := request(app, "GET", "/files", nil, "")
	if listing.Code != 200 || !strings.Contains(listing.Body.String(), name) || !strings.Contains(listing.Body.String(), "Ảnh Cầu Giấy (2).png") {
		t.Fatalf("uploaded tệp missing from response: %s", listing.Body.String())
	}
	path := "/download?name=" + url.QueryEscape(name)
	download := request(app, "GET", path, nil, "")
	if download.Code != 200 || !bytes.Equal(download.Body.Bytes(), data) ||
		!strings.Contains(download.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download returned %d or different bytes", download.Code)
	}
}

func TestInterruptedUploadAndLocalIsolation(t *testing.T) {
	app := testApp(t)
	body, contentType := createUpload(t, app.formToken, "interrupted.txt", []byte("partial"), false)
	if res := request(app, "POST", "/upload", body, contentType); res.Code != 400 {
		t.Fatalf("interrupted upload returned %d", res.Code)
	}
	entries, err := os.ReadDir(app.storage.Name())
	if err != nil || len(entries) != 0 {
		t.Fatalf("interrupted upload left files: %v, %v", entries, err)
	}

	hide := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(hide, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(hide, filepath.Join(app.storage.Name(), "link.txt")); err == nil {
		if res := request(app, "GET", "/download?name=link.txt", nil, ""); res.Code != 404 {
			t.Fatalf("symlink to outside storage returned %d", res.Code)
		}
	}
	req := httptest.NewRequest("GET", "http://untrusted.example:8787/", nil)
	req.RemoteAddr = "192.168.1.8:12345"
	res := httptest.NewRecorder()
	app.ServeHTTP(res, req)
	if res.Code != 403 {
		t.Fatalf("unrecognized host returned %d", res.Code)
	}
}

func TestConcurrentUploadsKeepEachFile(t *testing.T) {
	app := testApp(t)
	var group sync.WaitGroup
	for i := range 8 {
		group.Go(func() {
			if err := app.saveFile(strings.NewReader(strings.Repeat("a", i)), "same.txt"); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	files, err := app.files()
	if err != nil || len(files) != 8 {
		t.Fatalf("expected eight completed files: %v, %v", files, err)
	}
	lengths := make(map[int]bool)
	for _, file := range files {
		content, err := app.storage.ReadFile(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		lengths[len(content)] = true
	}
	if len(lengths) != 8 {
		t.Fatalf("expected eight distinct uploads, got lengths %v", lengths)
	}
}

func TestUploadSkipsFilenameReservedByPhone(t *testing.T) {
	app := testApp(t)
	const name = "BrightM8-1.0.apk"
	claim := ".reserve-" + name
	if err := app.storage.WriteFile(claim, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.saveFile(strings.NewReader("apk contents"), name); err != nil {
		t.Fatal(err)
	}
	if _, err := app.storage.Lstat(claim); err != nil {
		t.Fatalf("upload removed another writer's reservation: %v", err)
	}
	files, err := app.files()
	const want = "BrightM8-1.0 (2).apk"
	if err != nil || len(files) != 1 || files[0].Name != want {
		t.Fatalf("upload did not use a separate filename: %v, %v", files, err)
	}
}

func createUpload(t *testing.T, token, name string, data []byte, complete bool) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("token", token); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("files", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if complete {
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return &body, writer.FormDataContentType()
}
