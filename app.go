package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/skip2/go-qrcode"
)

//go:embed web/*
var web embed.FS

var pages = template.Must(template.ParseFS(web, "web/index.html"))

const maxUpload = 20 << 30

type transferApp struct {
	*http.ServeMux
	storage   *os.Root
	urls      []string
	hosts     map[string]bool
	formToken string
	qr        []byte
}

type page struct {
	Desktop        bool
	Folder         string
	Addresses      []string
	Token          string
	Message, Error string
	Files          []sharedFile
	Preview        string
	MediaType      string
}

func newApp(storage *os.Root, port int, ips []string) (*transferApp, error) {
	portString := strconv.Itoa(port)
	app := &transferApp{
		ServeMux: http.NewServeMux(),
		storage:  storage,
		hosts: map[string]bool{
			net.JoinHostPort("127.0.0.1", portString): true,
			net.JoinHostPort("localhost", portString): true,
		},
		formToken: randomSecret(),
	}

	for _, ip := range ips {
		host := net.JoinHostPort(ip, portString)
		app.hosts[host] = true
		app.urls = append(app.urls, "http://"+host)
	}
	if len(app.urls) != 0 {
		qr, err := qrcode.Encode(app.urls[0], qrcode.Medium, 240)
		if err != nil {
			return nil, err
		}
		app.qr = qr
	}

	app.HandleFunc("GET /{$}", app.home)
	app.HandleFunc("GET /files", app.fileList)
	app.HandleFunc("POST /upload", app.upload)
	app.HandleFunc("POST /open-folder", app.openFolder)
	app.HandleFunc("GET /download", app.download)
	app.HandleFunc("GET /preview", app.preview)
	app.HandleFunc("GET /media", app.media)
	app.HandleFunc("GET /qr.png", app.showQR)
	app.HandleFunc("GET /style.css", static("web/style.css", "text/css; charset=utf-8"))
	app.HandleFunc("GET /upload.js", static("web/upload.js", "text/javascript; charset=utf-8"))
	return app, nil
}

func randomSecret() string {
	var value [24]byte
	rand.Read(value[:])
	return hex.EncodeToString(value[:])
}

func (app *transferApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; media-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")

	peer := peerIP(r)
	if !app.hosts[r.Host] || peer == nil || !peer.IsPrivate() && !peer.IsLoopback() {
		http.Error(w, "WiFiBox chỉ nhận kết nối qua địa chỉ mạng nội bộ đang hiển thị trong app.", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost {
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "http://"+r.Host {
			http.Error(w, "Yêu cầu không hợp lệ.", http.StatusForbidden)
			return
		}
	}
	app.ServeMux.ServeHTTP(w, r)
}

func peerIP(r *http.Request) net.IP {
	addr, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return nil
	}
	return net.ParseIP(addr)
}

func desktop(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.Host)
	return err == nil && peerIP(r).IsLoopback() && (host == "127.0.0.1" || host == "localhost")
}

func sameSecret(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (app *transferApp) home(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, page{Message: r.URL.Query().Get("message")})
}

func (app *transferApp) fileList(w http.ResponseWriter, r *http.Request) {
	files, err := app.files()
	if err != nil {
		log.Print(err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var body bytes.Buffer
	if err := pages.ExecuteTemplate(&body, "fileList", files); err != nil {
		log.Print(err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = body.WriteTo(w)
}

func (app *transferApp) render(w http.ResponseWriter, r *http.Request, status int, view page) {
	view.Desktop = desktop(r) && runtime.GOOS != "android"
	view.Token = app.formToken
	if view.Desktop {
		view.Folder = app.storage.Name()
		view.Addresses = app.urls
	}
	if view.Preview == "" {
		var err error
		view.Files, err = app.files()
		if err != nil {
			view.Error = "Không mở được danh sách trong thư mục WiFiBox."
			log.Print(err)
		}
	}
	var body bytes.Buffer
	if err := pages.Execute(&body, view); err != nil {
		log.Print(err)
		http.Error(w, "Không mở được giao diện WiFiBox.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = body.WriteTo(w)
}

func (app *transferApp) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "Không nhận được tệp.", http.StatusBadRequest)
		return
	}
	key, err := reader.NextPart()
	if err != nil || key.FormName() != "token" || key.FileName() != "" {
		http.Error(w, "Yêu cầu không hợp lệ. Hãy tải lại trang.", http.StatusForbidden)
		return
	}
	token, err := io.ReadAll(io.LimitReader(key, 128))
	if err != nil || !sameSecret(string(token), app.formToken) {
		http.Error(w, "Yêu cầu không hợp lệ. Hãy tải lại trang.", http.StatusForbidden)
		return
	}

	count := 0
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil && part.FormName() == "files" && part.FileName() != "" {
			err = app.saveFile(part, uploadName(part.FileName()))
			if err == nil {
				count++
				continue
			}
		}
		if err == nil {
			err = errors.New("invalid file part")
		}
		log.Printf("Nhận tệp: %v", err)
		status := http.StatusBadRequest
		failure := "Không nhận đủ dữ liệu tệp. Kiểm tra kết nối giữa hai thiết bị rồi thử lại."
		var limit *http.MaxBytesError
		var storagePath *os.PathError
		var storageMove *os.LinkError
		switch {
		case errors.As(err, &limit):
			status = http.StatusRequestEntityTooLarge
			failure = "Mỗi lượt gửi tối đa 20 GB. Hãy chia tệp thành nhiều lượt."
		case errors.Is(err, syscall.ENOSPC):
			status = http.StatusInsufficientStorage
			failure = "Thiết bị nhận đã hết chỗ trống để lưu tệp."
		case errors.As(err, &storagePath), errors.As(err, &storageMove):
			status = http.StatusInternalServerError
			failure = "WiFiBox không ghi được tệp vào kho trên thiết bị nhận."
		}
		if count > 0 {
			failure = fmt.Sprintf("Đã lưu %d tệp trước khi gặp lỗi. %s", count, failure)
		}
		app.uploadResult(w, r, status, failure)
		return
	}
	if count == 0 {
		app.uploadResult(w, r, http.StatusBadRequest, "Chọn ít nhất một tệp để gửi.")
		return
	}
	app.uploadResult(w, r, http.StatusOK, fmt.Sprintf("Đã nhận %d tệp.", count))
}

func (app *transferApp) uploadResult(w http.ResponseWriter, r *http.Request, status int, message string) {
	if r.Header.Get("X-WiFiBox-Upload") == "1" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		fmt.Fprint(w, message)
		return
	}
	if status == http.StatusOK {
		http.Redirect(w, r, "/?message="+url.QueryEscape(message), http.StatusSeeOther)
		return
	}
	app.render(w, r, status, page{Error: message})
}

func (app *transferApp) openFolder(w http.ResponseWriter, r *http.Request) {
	if !desktop(r) {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil || !sameSecret(r.PostForm.Get("token"), app.formToken) {
		http.Error(w, "Yêu cầu không hợp lệ. Hãy tải lại trang.", http.StatusForbidden)
		return
	}
	if err := openTarget(app.storage.Name()); err != nil {
		app.render(w, r, http.StatusInternalServerError, page{Error: "Không tự mở được thư mục. Bạn có thể mở bằng đường dẫn bên dưới."})
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (app *transferApp) openFile(w http.ResponseWriter, r *http.Request) (*os.File, os.FileInfo) {
	name := r.URL.Query().Get("name")
	if !isShareName(name) {
		http.NotFound(w, r)
		return nil, nil
	}
	entry, err := app.storage.Lstat(name)
	if err != nil || !entry.Mode().IsRegular() {
		http.NotFound(w, r)
		return nil, nil
	}
	file, err := app.storage.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return nil, nil
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		http.NotFound(w, r)
		return nil, nil
	}
	return file, info
}

func (app *transferApp) download(w http.ResponseWriter, r *http.Request) {
	file, info := app.openFile(w, r)
	if file == nil {
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (app *transferApp) preview(w http.ResponseWriter, r *http.Request) {
	file, info := app.openFile(w, r)
	if file == nil {
		return
	}
	defer file.Close()
	mediaType := strings.SplitN(mediaTypes[strings.ToLower(filepath.Ext(info.Name()))], "/", 2)[0]
	if mediaType == "" {
		http.NotFound(w, r)
		return
	}
	app.render(w, r, http.StatusOK, page{Preview: info.Name(), MediaType: mediaType})
}

func (app *transferApp) media(w http.ResponseWriter, r *http.Request) {
	file, info := app.openFile(w, r)
	if file == nil {
		return
	}
	defer file.Close()
	mediaType := mediaTypes[strings.ToLower(filepath.Ext(info.Name()))]
	if mediaType == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mediaType)
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (app *transferApp) showQR(w http.ResponseWriter, r *http.Request) {
	if !desktop(r) || app.qr == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(app.qr)
}

func static(path, contentType string) http.HandlerFunc {
	data, err := web.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(data)
	}
}
