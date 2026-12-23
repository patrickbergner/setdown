package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// startLongRun starts the test binary as setdown on a document that keeps Typst busy for some seconds, in a process group
// of its own, and returns it with what it says and the name of its output.
func startLongRun(t *testing.T) (cmd *exec.Cmd, stderr *bytes.Buffer, out string) {
	t.Helper()
	work := sandbox(t)
	para := strings.Repeat("Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt. ", 6)
	if err := os.WriteFile(filepath.Join(work, "long.md"), []byte(strings.Repeat(para+"\n\n", 6000)), 0o644); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out = filepath.Join(work, "long.pdf")
	stderr = &bytes.Buffer{}
	cmd = exec.Command(self, filepath.Join(work, "long.md"), out)
	cmd.Env = append(os.Environ(), "SETDOWN_TEST_AS_MAIN=1")
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })
	return cmd, stderr, out
}

// Ctrl+Break, which reaches the whole process group as Ctrl+C reaches the console: Typst ends, and setdown waits for
// it and exits with its exit code.
func TestCtrlBreak(t *testing.T) {
	cmd, stderr, out := startLongRun(t)
	time.Sleep(2 * time.Second) // unpacking and starting Typst
	event := syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")
	if ok, _, err := event.Call(syscall.CTRL_BREAK_EVENT, uintptr(cmd.Process.Pid)); ok == 0 {
		t.Skipf("GenerateConsoleCtrlEvent: %v (no console?)", err)
	}
	err := cmd.Wait()
	if code := uint32(cmd.ProcessState.ExitCode()); code != statusControlCExit {
		t.Errorf("setdown: %v, exit code %#x, want Typst's %#x\n%s", err, code, statusControlCExit, stderr.String())
	}
	if strings.Contains(stderr.String(), "wrote") {
		t.Errorf("setdown reported a PDF: %s", stderr.String())
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a PDF was written")
	}
}

// typstOf returns the process ID of the Typst that a setdown process runs, 0 while there is none.
func typstOf(t *testing.T, setdown int) uint32 {
	t.Helper()
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(snapshot)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = syscall.Process32First(snapshot, &p); err == nil; err = syscall.Process32Next(snapshot, &p) {
		if p.ParentProcessID == uint32(setdown) && syscall.UTF16ToString(p.ExeFile[:]) == "typst.exe" {
			return p.ProcessID
		}
	}
	return 0
}

// A Typst that crashes says nothing itself, so setdown does, and exits with the same code.
func TestTypstCrashed(t *testing.T) {
	const accessViolation = 0xC0000005
	cmd, stderr, out := startLongRun(t)
	var typst uint32
	deadline := time.Now().Add(30 * time.Second)
	for ; typst == 0; typst = typstOf(t, cmd.Process.Pid) {
		if time.Now().After(deadline) {
			t.Fatalf("Typst did not start\n%s", stderr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|syscall.PROCESS_QUERY_INFORMATION, false, typst)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	// Windows lists a process while it still creates it, and ended then, it never started: setdown would report that. So
	// wait until Typst has used some processor time.
	for {
		var created, exited, kernel, user syscall.Filetime
		if err := syscall.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
			t.Fatal(err)
		}
		if user.LowDateTime > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Typst did not get going\n%s", stderr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.TerminateProcess(h, accessViolation); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	if code := uint32(cmd.ProcessState.ExitCode()); code != accessViolation {
		t.Errorf("setdown: %v, exit code %#x, want Typst's %#x", err, code, accessViolation)
	}
	if want := "setdown: Typst crashed, with exit code 0xc0000005\n"; !strings.HasSuffix(stderr.String(), want) {
		t.Errorf("stderr %q, want %q", stderr.String(), want)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a PDF was written")
	}
}
