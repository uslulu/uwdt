package backend

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func TestHelperProcessGroup(t *testing.T) {
	if os.Getenv("UWDT_TEST_GROUP_CHILD") == "1" {
		for i := 0; i < 2; i++ {
			if err := detachHelperGroup(); err != nil {
				t.Fatal(err)
			}
			if syscall.Getpgrp() != os.Getpid() {
				t.Fatal("helper still belongs to launcher group")
			}
		}
		return
	}
	for _, leader := range []bool{false, true} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessGroup$")
		cmd.Env = append(os.Environ(), "UWDT_TEST_GROUP_CHILD=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: leader}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("group leader=%t: %v: %s", leader, err, out)
		}
	}
}
