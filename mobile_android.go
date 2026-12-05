package main

/*
#include <jni.h>

static const char* utfChars(JNIEnv* env, jstring value) {
	return (*env)->GetStringUTFChars(env, value, NULL);
}
static void releaseUtfChars(JNIEnv* env, jstring value, const char* chars) {
	(*env)->ReleaseStringUTFChars(env, value, chars);
}
*/
import "C"

import (
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type androidHost struct {
	server   *http.Server
	root     *os.Root
	mu       sync.Mutex
	requests sync.WaitGroup
	stopped  bool
}

var nativeHost *androidHost
var nativeMu sync.Mutex

func javaString(env *C.JNIEnv, value C.jstring) string {
	input := C.utfChars(env, value)
	if input == nil {
		return ""
	}
	defer C.releaseUtfChars(env, value, input)
	return C.GoString(input)
}

//export Java_com_wifibox_NativeBridge_start
func Java_com_wifibox_NativeBridge_start(env *C.JNIEnv, _ C.jobject, path C.jstring, port C.jint, addresses C.jstring) C.jboolean {
	nativeMu.Lock()
	defer nativeMu.Unlock()

	if nativeHost != nil {
		return C.JNI_FALSE
	}
	root, err := os.OpenRoot(javaString(env, path))
	if err != nil {
		log.Print(err)
		return C.JNI_FALSE
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", strconv.Itoa(int(port))))
	if err != nil {
		log.Print(err)
		root.Close()
		return C.JNI_FALSE
	}
	app, err := newApp(root, listener.Addr().(*net.TCPAddr).Port, strings.Fields(javaString(env, addresses)))
	if err != nil {
		log.Print(err)
		listener.Close()
		root.Close()
		return C.JNI_FALSE
	}

	host := &androidHost{root: root}
	host.server = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host.mu.Lock()
			if host.stopped {
				host.mu.Unlock()
				http.Error(w, "WiFiBox đã dừng.", http.StatusServiceUnavailable)
				return
			}
			host.requests.Add(1)
			host.mu.Unlock()
			defer host.requests.Done()
			app.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	nativeHost = host
	go host.server.Serve(listener)
	return C.JNI_TRUE
}

//export Java_com_wifibox_NativeBridge_stop
func Java_com_wifibox_NativeBridge_stop(env *C.JNIEnv, self C.jobject) {
	nativeMu.Lock()
	defer nativeMu.Unlock()
	host := nativeHost
	if host == nil {
		return
	}
	nativeHost = nil

	host.mu.Lock()
	host.stopped = true
	host.mu.Unlock()
	host.server.Close()
	go func() {
		host.requests.Wait()
		host.root.Close()
	}()
}
