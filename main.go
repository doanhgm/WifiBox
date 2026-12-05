package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"
)

func main() {
	port := flag.Int("port", 8787, "cổng HTTP")
	folder := flag.String("folder", "", "thư mục chia sẻ trên máy tính")
	noBrowser := flag.Bool("no-browser", false, "không tự mở trình duyệt")
	flag.Parse()

	if err := run(*port, *folder, *noBrowser); err != nil {
		fmt.Fprintln(os.Stderr, "\nKhông mở được WiFiBox:", err)
		if runtime.GOOS == "windows" && !*noBrowser {
			fmt.Println("Nhấn Enter để đóng.")
			fmt.Fscanln(os.Stdin)
		}
		os.Exit(1)
	}
}

func run(port int, folder string, noBrowser bool) error {
	if folder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		folder = filepath.Join(home, "WiFiBox")
	}
	folder, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	storage, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer storage.Close()

	ln, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("không thể mở cổng %d (%w)", port, err)
	}
	defer ln.Close()

	port = ln.Addr().(*net.TCPAddr).Port
	ips := localIPv4()
	app, err := newApp(storage, port, ips)
	if err != nil {
		return err
	}
	localURL := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	fmt.Printf("WiFiBox đang chạy\nMáy tính: %s\n", localURL)
	for _, ip := range ips {
		fmt.Printf("Điện thoại / TV: http://%s\n", net.JoinHostPort(ip, strconv.Itoa(port)))
	}
	fmt.Printf("Thư mục: %s\n\nGiữ cửa sổ này mở trong lúc truyền. Đóng cửa sổ để dừng.\n", folder)

	server := &http.Server{
		Handler:           app,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	closed := make(chan error, 1)
	go func() { closed <- server.Serve(ln) }()
	if !noBrowser {
		if err := openTarget(localURL); err != nil {
			log.Printf("Mở trình duyệt rồi nhập %s", localURL)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	select {
	case <-ctx.Done():
		return server.Close()
	case err := <-closed:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func localIPv4() []string {
	addrs, _ := net.InterfaceAddrs()
	var ips []string
	for _, addr := range addrs {
		ip, _, _ := net.ParseCIDR(addr.String())
		if ip != nil && ip.To4() != nil && ip.IsPrivate() {
			ips = append(ips, ip.String())
		}
	}
	slices.Sort(ips)
	ips = slices.Compact(ips)

	// A UDP connect asks the OS which adapter it would use without sending a packet.
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err == nil {
		primary := conn.LocalAddr().(*net.UDPAddr).IP.String()
		conn.Close()
		if index := slices.Index(ips, primary); index > 0 {
			copy(ips[1:index+1], ips[:index])
			ips[0] = primary
		}
	}
	return ips
}

func openTarget(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		if filepath.IsAbs(target) {
			cmd = exec.Command("explorer.exe", target)
		} else {
			cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target)
		}
	case "darwin":
		cmd = exec.Command("open", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
