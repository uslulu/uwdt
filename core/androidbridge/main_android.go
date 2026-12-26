package main

/*
#include <stdlib.h>
*/
import "C"
import (
	"strings"
	"sync"
	"time"
	core "wg-turn-client"
)

func main() {}

var session struct {
	sync.Mutex
	client *core.Core
	done   chan struct{}
}

//export uwStart
func uwStart(link, id *C.char) *C.char {
	cfg, err := profile(C.GoString(link), C.GoString(id))
	if err != nil {
		return C.CString("invalid")
	}
	session.Lock()
	if session.client != nil {
		session.Unlock()
		return C.CString("busy")
	}
	core.ResetSessionState()
	c := core.New(cfg)
	done := make(chan struct{})
	session.client = c
	session.done = done
	session.Unlock()
	defer func() {
		session.Lock()
		session.client = nil
		close(done)
		session.Unlock()
	}()
	events, err := c.Start()
	if err != nil {
		c.Stop()
		return C.CString("start")
	}
	ready := false
	for ev := range events {
		if ev.Name == "wg_config" && !ready {
			ready = true
			publishConfig(ev.Data)
		}
		if ev.Name == "captcha_required" || ev.Type == core.EventError || strings.Contains(ev.Message, "FATAL_AUTH") {
			c.Stop()
			for range events {
			}
			return C.CString("auth")
		}
	}
	return C.CString("stopped")
}

var pending struct {
	sync.Mutex
	value string
}

func publishConfig(s string) { pending.Lock(); pending.value = s; pending.Unlock() }

//export uwPoll
func uwPoll() *C.char {
	pending.Lock()
	defer pending.Unlock()
	if pending.value == "" {
		return nil
	}
	result := C.CString(pending.value)
	pending.value = ""
	return result
}

//export uwStop
func uwStop() {
	session.Lock()
	c, done := session.client, session.done
	session.Unlock()
	if c != nil {
		c.Stop()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
	publishConfig("")
}
