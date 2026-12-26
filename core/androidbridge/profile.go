package main

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	core "wg-turn-client"
)

func profile(raw, id string) (core.Config, error) {
	c := core.Config{DeviceID: id, Listen: "127.0.0.1:0", Workers: 9, Fingerprint: "android", ObfsMode: "audio"}
	bad := errors.New("invalid server link")
	raw = strings.TrimSpace(raw)
	var hashes string
	switch {
	case strings.HasPrefix(raw, "wdtt://"):
		body, _, _ := strings.Cut(strings.TrimPrefix(raw, "wdtt://"), "#")
		parts := strings.SplitN(body, ":", 6)
		if len(parts) < 5 {
			return c, bad
		}
		c.PeerAddr = net.JoinHostPort(parts[0], parts[1])
		c.Password = parts[4]
		if len(parts) == 6 {
			hashes = parts[5]
		}
	case strings.HasPrefix(raw, "qwdtt://config?"):
		u, err := url.Parse(raw)
		if err != nil {
			return c, bad
		}
		q := u.Query()
		c.PeerAddr = q.Get("peer")
		c.Password = q.Get("pass")
		hashes = q.Get("hashes")
		if n, err := strconv.Atoi(q.Get("workers")); err == nil && n >= 9 && n <= 108 {
			c.Workers = n
		}
	default:
		return c, bad
	}
	host, port, err := net.SplitHostPort(c.PeerAddr)
	n, e := strconv.Atoi(port)
	if err != nil || host == "" || e != nil || n < 1 || n > 65535 || c.Password == "" || strings.ContainsAny(c.Password, "\x00\r\n|") {
		return c, bad
	}
	c.Hashes = core.ParseHashes(hashes)
	if hashes != "" && len(c.Hashes) == 0 {
		return c, bad
	}
	return c, nil
}

func main() {}
