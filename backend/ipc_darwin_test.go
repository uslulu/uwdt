package backend

import (
	"encoding/json"
	"errors"
	"golang.org/x/sys/unix"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHelperPeerCredentials(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "uwdt-peer-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	addr := &net.UnixAddr{Name: filepath.Join(dir, "sock"), Net: "unix"}
	ln, err := net.ListenUnix("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := net.DialUnix("unix", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	peer, err := ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if err := checkPeer(c, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if err := checkPeer(c, os.Getpid()+1); err == nil {
		t.Fatal("wrong PID accepted")
	}
	if err := checkPeer(peer, 0); (err == nil) != (os.Geteuid() == 0) {
		t.Fatalf("root check: %v", err)
	}
}
func TestSetupFrame(t *testing.T) {
	a, b := unixConnPair(t)
	setup := tunnelSetup{Address: xrayTunAddr, MTU: 1300, Tunnels: []string{"0.0.0.0/1", "128.0.0.0/1"}, Rules: strings.Fields(strings.Repeat("192.0.2.0/24 ", 10000))}
	if err := setup.validate(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- sendSetup(a, setup) }()
	b.SetReadDeadline(time.Now().Add(3 * time.Second))
	r := helperScanner(b)
	var got tunnelSetup
	if !r.Scan() || json.Unmarshal(r.Bytes(), &got) != nil || len(got.Rules) != len(setup.Rules) {
		t.Fatal("incomplete setup", r.Err())
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"0.0.0.0/0", "-interface", "::ffff:192.0.2.0/120", "bad"} {
		setup.Tunnels = []string{value}
		if setup.validate() == nil {
			t.Errorf("accepted %q", value)
		}
	}
	setup.Rules = []string{strings.Repeat("x", helperFrameLimit)}
	if sendSetup(a, setup) == nil {
		t.Fatal("unbounded frame")
	}
}

func TestOversizedRefreshKeepsSocket(t *testing.T) {
	a, b := unixConnPair(t)
	if err := helperCallWithin(a, "rules", []string{strings.Repeat("x", helperFrameLimit)}, nil, time.Second); err == nil || !strings.Contains(err.Error(), "слишком много") {
		t.Fatal(err)
	}
	if err := writeHelperFrame(a, helperRequest{Op: "diag"}); err != nil {
		t.Fatal(err)
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	r := helperScanner(b)
	var req helperRequest
	if !r.Scan() || json.Unmarshal(r.Bytes(), &req) != nil || req.Op != "diag" {
		t.Fatal("stream corrupted", r.Err())
	}
}

func TestAbortSetupReportsRollbackFailure(t *testing.T) {
	for _, msg := range []string{"", "DNS restore failed"} {
		a, b := unixConnPair(t)
		go func() {
			var req helperRequest
			if json.NewDecoder(b).Decode(&req) != nil || req.Op != "down" {
				b.Close()
				return
			}
			json.NewEncoder(b).Encode(wgHelperMsg{ID: req.ID, Error: msg})
		}()
		err := abortSetup(a, os.ErrInvalid)
		if !errors.Is(err, os.ErrInvalid) || (rollbackFailure(err) != nil) != (msg != "") {
			t.Fatal("lost setup or cleanup result", err)
		}
	}
}

func TestHelperFragmentedDescriptor(t *testing.T) {
	receiver, sender := unixConnPair(t)
	src, err := os.CreateTemp(t.TempDir(), "fake-interface")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if _, err = src.WriteAt([]byte("test"), 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err = sender.WriteMsgUnix([]byte("{\"log\":\"ready\"}\n{\"na"), unix.UnixRights(int(src.Fd())), nil); err != nil {
		t.Fatal(err)
	}
	if _, err = sender.Write([]byte("me\":\"utun-test\"}\n")); err != nil {
		t.Fatal(err)
	}
	if err = sender.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	var logged string
	f, name, err := recvTunFD(receiver, func(s string) { logged = s })
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if name != "utun-test" || logged != "ready" {
		t.Fatal("lost setup response")
	}
	flags, err := unix.FcntlInt(f.Fd(), unix.F_GETFD, 0)
	if err != nil || flags&unix.FD_CLOEXEC == 0 {
		t.Fatal("missing close-on-exec")
	}
	var data [4]byte
	if _, err = f.ReadAt(data[:], 0); err != nil || string(data[:]) != "test" {
		t.Fatal("wrong file descriptor")
	}
}
