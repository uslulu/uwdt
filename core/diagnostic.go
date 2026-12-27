package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"time"
)

// diagnosticf accepts a static format from the core and only non-sensitive
// counters, timings and fixed error categories. Never call String or Error
// on a network object: either can contain a complete request or credentials.
// The process-wide Go logger belongs to the host, not to this session.
func diagnosticf(format string, args ...any) {
	if c := getActiveCore(); c != nil {
		c.logDiagnostic(formatDiagnostic(format, args...))
	}
}

func formatDiagnostic(format string, args ...any) string {
	safe := make([]any, len(args))
	for i, arg := range args {
		switch v := arg.(type) {
		case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, time.Duration:
			safe[i] = v
		case SessionErrorType:
			switch v {
			case SessionErrorAddressDead, SessionErrorWrapTimeout, SessionErrorAuth, SessionErrorFatal, SessionErrorNetwork:
				safe[i] = string(v)
			default:
				safe[i] = "unknown"
			}
		case error:
			safe[i] = diagnosticCause(v)
		default:
			safe[i] = "[скрыто]"
		}
	}
	return fmt.Sprintf(format, safe...)
}

func diagnosticCause(err error) string {
	var timeout net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "отмена"
	case errors.Is(err, syscall.ENETUNREACH):
		return "network is unreachable"
	case errors.Is(err, syscall.EADDRNOTAVAIL):
		return "can't assign requested address"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.EACCES):
		return "permission denied"
	case errors.Is(err, io.EOF):
		return "EOF"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	}
	return "ошибка операции"
}
