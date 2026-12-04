package core

import (
	"context"
	"crypto/rand"
	goembed "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed web/*.html web/*.css
var webPages goembed.FS

func listenWeb(port uint16) (net.Listener, error) {
	return net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
}

func localWebURL(listener net.Listener) string {
	return fmt.Sprintf("http://127.0.0.1:%d", listener.Addr().(*net.TCPAddr).Port)
}

// LANURLs returns private IPv4 URLs for active network interfaces.
func LANURLs(localURL string) []string {
	interfaces, _ := net.Interfaces()
	var addresses []net.IP
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		items, _ := iface.Addrs()
		for _, item := range items {
			ip, _, err := net.ParseCIDR(item.String())
			if err == nil {
				addresses = append(addresses, ip)
			}
		}
	}
	return lanURLs(localURL, addresses)
}

func lanURLs(localURL string, addresses []net.IP) []string {
	var urls []string
	for _, ip := range addresses {
		if ip.To4() != nil && ip.IsPrivate() {
			urls = append(urls, strings.Replace(localURL, "127.0.0.1", ip.String(), 1))
		}
	}
	slices.Sort(urls)
	return slices.Compact(urls)
}

func writePage(w http.ResponseWriter, name string) {
	data, err := webPages.ReadFile("web/" + name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// oneShot returns a channel and a function that closes it once, also when a page submits twice.
func oneShot() (<-chan struct{}, func()) {
	done := make(chan struct{})
	var once sync.Once
	return done, func() { once.Do(func() { close(done) }) }
}

// serveUntil serves mux on a random IPv4 port until done closes.
// The URL has a random path prefix: other web pages in the browser cannot guess it, so they cannot post to it.
func serveUntil(mux http.Handler, done <-chan struct{}, ready func(url string)) error {
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	prefix := "/" + hex.EncodeToString(token)
	listener, err := listenWeb(0)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: http.StripPrefix(prefix, mux)}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	ready(localWebURL(listener) + prefix + "/")
	select {
	case <-done:
	case err := <-failed:
		return err
	}
	// Shutdown lets the request that closed done send its response. A browser can also open
	// connections that never send a request, and Shutdown waits up to 5s for them, so close those.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err = server.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		return server.Close()
	}
	return err
}
