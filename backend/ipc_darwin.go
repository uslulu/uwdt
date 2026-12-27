package backend

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"time"

	"golang.org/x/sys/unix"
)

// Same executable on both ends. Only the socket path and parent PID go
// through the authorization dialog. No privileged reads from a user path.
type tunnelSetup struct {
	Address                                 string
	MTU                                     int
	Excludes, Rules, Tunnels, DiagnosticIPs []string
}

const helperFrameLimit = 4 << 20

func helperScanner(conn *net.UnixConn) *bufio.Scanner {
	s := bufio.NewScanner(conn)
	s.Buffer(make([]byte, 8192), helperFrameLimit)
	return s
}

func checkPeer(conn *net.UnixConn, parentPID int) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var check error
	err = raw.Control(func(fd uintptr) {
		if parentPID == 0 {
			cred, e := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
			if e != nil {
				check = e
			} else if cred.Uid != 0 {
				check = fmt.Errorf("helper не имеет прав root")
			}
		} else {
			pid, e := unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
			if e != nil {
				check = e
			} else if pid != parentPID {
				check = fmt.Errorf("неверный PID приложения")
			}
		}
	})
	if err != nil {
		return err
	}
	return check
}

func (s tunnelSetup) validate() error {
	addr, err := netip.ParsePrefix(s.Address)
	if err != nil || !addr.Addr().Is4() {
		return fmt.Errorf("ожидался IPv4-адрес интерфейса с префиксом")
	}
	if s.MTU < 576 || s.MTU > 65535 {
		return fmt.Errorf("недопустимый MTU")
	}
	for _, route := range s.Tunnels {
		p, err := netip.ParsePrefix(route)
		if err == nil && p.Addr().Is6() && p.Bits() == 0 {
			return fmt.Errorf("полный IPv6-туннель (::/0) на macOS не поддерживается")
		}
		if err != nil || p.Addr().Is4In6() || p.Bits() == 0 {
			return fmt.Errorf("недопустимый маршрут туннеля: %q", route)
		}
	}
	return nil
}

func sendSetup(conn *net.UnixConn, s tunnelSetup) error {
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	defer conn.SetWriteDeadline(time.Time{})
	return writeHelperFrame(conn, s)
}
func writeHelperFrame(conn *net.UnixConn, frame any) error {
	data, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	if len(data) >= helperFrameLimit {
		return fmt.Errorf("слишком много правил туннеля")
	}
	_, err = conn.Write(append(data, '\n'))
	return err
}
