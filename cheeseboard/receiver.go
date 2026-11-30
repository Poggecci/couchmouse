package main

import (
	"embed"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"
)

//go:embed all:web
var embedded embed.FS

func receiverAssets(port int) (fs.FS, error) {
	if port < 1 || port > 65535 {
		return nil, errors.New("the port must be between 1 and 65535")
	}
	assets, err := fs.Sub(embedded, "web")
	if err != nil {
		return nil, err
	}
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return nil, errors.New("the CouchMouse Web build is missing. See cheeseboard/README.md for build instructions")
	}
	return assets, nil
}

func listenReceiver(ip netip.Addr, port int) (net.Listener, error) {
	if !ip.Is4() || !(ip.IsLoopback() || ip.IsPrivate()) {
		return nil, errors.New("choose a loopback or private LAN IPv4 address")
	}
	return net.Listen("tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
}

func receiverAddress(host string, port int) string {
	if port == 80 {
		return host
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func receiverServer(b *board) *http.Server {
	return &http.Server{
		Handler: b, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 40 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10,
	}
}
