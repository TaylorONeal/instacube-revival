package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed ca.pem
var caPEM []byte

func getprop(k string) string {
	out, err := exec.Command("/system/bin/getprop", k).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

var (
	dnsMu   sync.Mutex
	dnsVal  string
	dnsTime time.Time
)

func dnsServer() string {
	dnsMu.Lock()
	defer dnsMu.Unlock()
	if dnsVal != "" && time.Since(dnsTime) < 60*time.Second {
		return dnsVal
	}
	v := getprop("dhcp.wlan0.dns1")
	if net.ParseIP(v) == nil {
		v = "1.1.1.1"
	}
	dnsVal, dnsTime = v, time.Now()
	return v
}

func setupNet() {
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{Timeout: 5 * time.Second}
			c, err := d.DialContext(ctx, "udp", net.JoinHostPort(dnsServer(), "53"))
			if err != nil {
				return d.DialContext(ctx, "udp", "1.1.1.1:53")
			}
			return c, nil
		},
	}
}

func haveNet() bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
			return true
		}
	}
	return false
}

func waitNet(timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		if haveNet() {
			return true
		}
		time.Sleep(3 * time.Second)
	}
	return haveNet()
}

func sntpQuery(addr string) (time.Time, error) {
	c, err := net.DialTimeout("udp", addr, 5*time.Second)
	if err != nil {
		return time.Time{}, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	req := make([]byte, 48)
	req[0] = 0x1b
	if _, err := c.Write(req); err != nil {
		return time.Time{}, err
	}
	resp := make([]byte, 48)
	n, err := c.Read(resp)
	if err != nil {
		return time.Time{}, err
	}
	if n < 48 {
		return time.Time{}, errors.New("short ntp reply")
	}
	sec := binary.BigEndian.Uint32(resp[40:])
	frac := binary.BigEndian.Uint32(resp[44:])
	if sec == 0 {
		return time.Time{}, errors.New("zero ntp time")
	}
	const ntpEpochOffset = 2208988800
	t := time.Unix(int64(sec)-ntpEpochOffset, int64(frac)*1e9>>32)
	return t, nil
}

func syncClock() bool {
	servers := []string{"time.google.com:123", "pool.ntp.org:123", "time.cloudflare.com:123", "216.239.35.0:123", "162.159.200.1:123"}
	for _, s := range servers {
		t, err := sntpQuery(s)
		if err != nil {
			logf("sntp %s: %v", s, err)
			continue
		}
		if t.Year() < 2025 {
			logf("sntp %s: implausible %v", s, t)
			continue
		}
		tv := syscall.NsecToTimeval(t.UnixNano())
		if err := syscall.Settimeofday(&tv); err != nil {
			logf("settimeofday: %v", err)
			return false
		}
		logf("clock set from %s: %s", s, t.UTC().Format(time.RFC3339))
		return true
	}
	return false
}

func newHTTPClient() *http.Client {
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(caPEM)
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{RootCAs: pool},
		DialContext:         (&net.Dialer{Timeout: 20 * time.Second}).DialContext,
		TLSHandshakeTimeout: 20 * time.Second,
		IdleConnTimeout:     30 * time.Second,
		MaxIdleConns:        2,
	}
	return &http.Client{Transport: tr, Timeout: 120 * time.Second}
}

// redactErr strips URLs out of errors.
func redactErr(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return scrub(fmt.Sprintf("%s: %v", ue.Op, ue.Err))
	}
	return scrub(err.Error())
}
