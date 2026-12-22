package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const typedPassword = "a typed password"

func buildBinary(t *testing.T) string {
	t.Helper()
	built := filepath.Join(t.TempDir(), "david")
	if printed, err := exec.Command("go", "build", "-o", built, ".").CombinedOutput(); err != nil {
		t.Fatalf("the build failed: %v\n%s", err, printed)
	}
	return built
}

func TestMain(tests *testing.M) {
	// Under these arguments the process is a shell with job control: it runs the hash command in a foreground
	// process group of its own and writes the command's process number and each stop's signal to its file 3.
	if len(os.Args) == 3 && os.Args[1] == "job-control-shell" {
		hashing, err := syscall.ForkExec(os.Args[2], []string{os.Args[2], "hash"}, &syscall.ProcAttr{Files: []uintptr{0, 1, 2}, Sys: &syscall.SysProcAttr{Foreground: true}})
		if err != nil {
			log.Fatal(err)
		}
		stops := os.NewFile(3, "stops")
		fmt.Fprintln(stops, hashing)
		for {
			var status syscall.WaitStatus
			if _, err := syscall.Wait4(hashing, &status, syscall.WUNTRACED, nil); err != nil {
				log.Fatal(err)
			}
			if !status.Stopped() {
				os.Exit(status.ExitStatus())
			}
			fmt.Fprintln(stops, int(status.StopSignal()))
		}
	}
	os.Exit(tests.Run())
}

// terminalSettings returns the settings of a pseudoterminal as the kernel reports them.
func terminalSettings(t *testing.T, commandTerminal *os.File) (settings syscall.Termios) {
	t.Helper()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, commandTerminal.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&settings))); errno != 0 {
		t.Fatal(errno)
	}
	return settings
}

// startHashOnTerminal starts a command that runs the hash command, in a session whose terminal is a new
// pseudoterminal, and returns once the prompt is printed. terminalEmulatorEnd is the end that a terminal emulator
// holds, commandTerminal is the end that the command reads, and before holds the settings that it had before.
func startHashOnTerminal(t *testing.T, hashing *exec.Cmd) (terminalEmulatorEnd, commandTerminal *os.File, before syscall.Termios, prompted io.Reader, printed *bytes.Buffer) {
	t.Helper()
	terminalEmulatorEnd, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { terminalEmulatorEnd.Close() })
	var number, unlocked uint32
	for request, argument := range map[uintptr]*uint32{syscall.TIOCSPTLCK: &unlocked, syscall.TIOCGPTN: &number} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, terminalEmulatorEnd.Fd(), request, uintptr(unsafe.Pointer(argument))); errno != 0 {
			t.Fatal(errno)
		}
	}
	commandTerminal, err = os.OpenFile(fmt.Sprint("/dev/pts/", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { commandTerminal.Close() })
	if before = terminalSettings(t, commandTerminal); before.Lflag&syscall.ECHO == 0 {
		t.Fatal("a new pseudoterminal has its echo off")
	}
	printed = new(bytes.Buffer)
	hashing.Stdin, hashing.Stdout = commandTerminal, printed
	// The session makes the pseudoterminal the command's controlling terminal, so a typed Ctrl-C signals it.
	hashing.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	prompted, err = hashing.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := hashing.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hashing.Process.Kill() })
	prompt := make([]byte, len("Password: "))
	if _, err := io.ReadFull(prompted, prompt); err != nil || string(prompt) != "Password: " {
		t.Fatalf("the hash command prompted with %q, %v", prompt, err)
	}
	return terminalEmulatorEnd, commandTerminal, before, prompted, printed
}

func TestHashReadsATypedPasswordWithTheEchoOff(t *testing.T) {
	hashing := exec.Command(buildBinary(t), "hash")
	terminalEmulatorEnd, commandTerminal, before, _, printed := startHashOnTerminal(t, hashing)
	if waiting := terminalSettings(t, commandTerminal); waiting.Lflag&syscall.ECHO != 0 {
		t.Fatalf("the terminal's local flags are %#o while the prompt waits", waiting.Lflag)
	}
	if _, err := terminalEmulatorEnd.WriteString(typedPassword + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := hashing.Wait(); err != nil {
		t.Fatal(err)
	}
	check, err := readPasswordHash(strings.TrimSuffix(printed.String(), "\n"))
	if err != nil || check.iterations != 600000 || !check.accepts(typedPassword) || check.accepts(typedPassword+"\n") {
		t.Fatalf("the hash command printed %q, which reads with %v", printed, err)
	}
	if after := terminalSettings(t, commandTerminal); after != before {
		t.Fatalf("the terminal's settings are %+v after the command and were %+v before it", after, before)
	}
	// The terminal emulator's end holds what the terminal showed, which a read without a wait returns.
	emulator := int(terminalEmulatorEnd.Fd())
	if err := syscall.SetNonblock(emulator, true); err != nil {
		t.Fatal(err)
	}
	shown := make([]byte, 4096)
	if count, _ := syscall.Read(emulator, shown); count > 0 {
		t.Fatalf("the terminal showed %q", shown[:count])
	}
}

func TestHashRestoresTheTerminalWhenASignalEndsIt(t *testing.T) {
	built := buildBinary(t)
	for name, deliver := range map[string]func(*exec.Cmd, *os.File) error{
		"a typed Ctrl-C": func(_ *exec.Cmd, terminalEmulatorEnd *os.File) error {
			_, err := terminalEmulatorEnd.WriteString("\x03")
			return err
		},
		"SIGTERM": func(hashing *exec.Cmd, _ *os.File) error { return hashing.Process.Signal(syscall.SIGTERM) },
		"SIGHUP":  func(hashing *exec.Cmd, _ *os.File) error { return hashing.Process.Signal(syscall.SIGHUP) },
	} {
		t.Run(name, func(t *testing.T) {
			hashing := exec.Command(built, "hash")
			terminalEmulatorEnd, commandTerminal, before, _, printed := startHashOnTerminal(t, hashing)
			if waiting := terminalSettings(t, commandTerminal); waiting.Lflag&syscall.ECHO != 0 {
				t.Fatalf("the terminal's local flags are %#o while the prompt waits", waiting.Lflag)
			}
			if _, err := terminalEmulatorEnd.WriteString("a part of a password"); err != nil {
				t.Fatal(err)
			}
			if err := deliver(hashing, terminalEmulatorEnd); err != nil {
				t.Fatal(err)
			}
			if err := hashing.Wait(); err == nil || printed.Len() > 0 {
				t.Fatalf("the hash command ended with %v and printed %q", err, printed)
			}
			if after := terminalSettings(t, commandTerminal); after != before {
				t.Fatalf("the terminal's settings are %+v after the signal and were %+v before the command", after, before)
			}
		})
	}
}

func TestHashStopsAtATypedCtrlZWithTheTerminalsSettings(t *testing.T) {
	stopsRead, stopsWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stopsRead.Close()
	// TestMain runs these arguments as a shell with job control, which writes the hash command's process
	// number and then the signal of each of its stops to its file 3.
	shell := exec.Command(os.Args[0], "job-control-shell", buildBinary(t))
	shell.ExtraFiles = []*os.File{stopsWrite}
	terminalEmulatorEnd, commandTerminal, before, prompted, printed := startHashOnTerminal(t, shell)
	stopsWrite.Close()
	stops := bufio.NewReader(stopsRead)
	var hashing, stopSignal int
	if _, err := fmt.Fscanln(stops, &hashing); err != nil {
		t.Fatal(err)
	}
	if _, err := terminalEmulatorEnd.WriteString("\x1a"); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fscanln(stops, &stopSignal); err != nil || syscall.Signal(stopSignal) != syscall.SIGTSTP {
		t.Fatalf("the shell saw the hash command stop under the signal %d, %v", stopSignal, err)
	}
	if stopped := terminalSettings(t, commandTerminal); stopped != before {
		t.Fatalf("the terminal's settings are %+v while the command is stopped and were %+v before it", stopped, before)
	}
	// A shell may change the terminal's settings while a job is stopped, as this erase character stands for.
	changed := before
	changed.Cc[syscall.VERASE] = 'H' - '@'
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, commandTerminal.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&changed))); errno != 0 {
		t.Fatal(errno)
	}
	if err := syscall.Kill(hashing, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	prompt := make([]byte, len("Password: "))
	if _, err := io.ReadFull(prompted, prompt); err != nil || string(prompt) != "Password: " {
		t.Fatalf("the continued hash command prompted with %q, %v", prompt, err)
	}
	withoutEcho := changed
	withoutEcho.Lflag &^= syscall.ECHO
	if continued := terminalSettings(t, commandTerminal); continued != withoutEcho {
		t.Fatalf("the terminal's settings are %+v while the continued command waits, and %+v are the changed settings without the echo", continued, withoutEcho)
	}
	if _, err := terminalEmulatorEnd.WriteString(typedPassword + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := shell.Wait(); err != nil {
		t.Fatal(err)
	}
	check, err := readPasswordHash(strings.TrimSuffix(printed.String(), "\n"))
	if err != nil || !check.accepts(typedPassword) {
		t.Fatalf("the hash command printed %q, which reads with %v", printed, err)
	}
	if after := terminalSettings(t, commandTerminal); after != changed {
		t.Fatalf("the terminal's settings are %+v after the command and were %+v when it continued", after, changed)
	}
}

func TestHashRefusesStandardInputThatIsNoTerminal(t *testing.T) {
	built := buildBinary(t)
	file, err := os.Create(filepath.Join(t.TempDir(), "password"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(typedPassword + "\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	for name, input := range map[string]io.Reader{"a pipe": strings.NewReader(typedPassword + "\n"), "a file": file, "no file": nil} {
		t.Run(name, func(t *testing.T) {
			hashing := exec.Command(built, "hash")
			hashing.Stdin = input
			var printed, refusal bytes.Buffer
			hashing.Stdout, hashing.Stderr = &printed, &refusal
			finished := make(chan error, 1)
			go func() { finished <- hashing.Run() }()
			select {
			case err := <-finished:
				if err == nil || printed.Len() > 0 || strings.Count(refusal.String(), "\n") != 1 || !strings.Contains(refusal.String(), "terminal") {
					t.Fatalf("the hash command ended with %v, printed %q, and refused with %q", err, &printed, &refusal)
				}
			case <-time.After(time.Minute):
				t.Fatal("the hash command waits")
			}
		})
	}
	// The command and the test share the file's position, which a read would have moved.
	if position, err := file.Seek(0, io.SeekCurrent); err != nil || position != 0 {
		t.Fatalf("the file's position is %d after the command, %v", position, err)
	}
}
