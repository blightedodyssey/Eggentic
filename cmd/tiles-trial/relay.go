package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// The relay sits between a disposable terminal window and the program in it.
// The trial can type into that program through a socket, and into nothing else:
// not into a window that happens to be in front.

// grace is how long a program may take to end when it is asked to.
var grace = 5 * time.Second

// relay runs a program on a pseudo-terminal of its own. What comes in on the
// first connection to the socket counts as typed, and the program ends with
// that connection. So nothing stays open when the trial is gone, whatever ended
// it. What the program draws is written down beside the socket.
func relay(sock string, argv []string) error {
	keys, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	_ = keys.(*net.UnixListener).SetDeadline(time.Now().Add(patience))
	line, err := keys.Accept()
	_ = keys.Close()
	if err != nil {
		return err
	}
	defer line.Close()
	master, slave, err := openPTY()
	if err != nil {
		return err
	}
	log, err := os.OpenFile(sock+".log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()

	size := winsize{Row: 40, Col: 160} // without a window
	if terminal(0) {
		was, err := raw(0)
		if err != nil {
			return err
		}
		defer func() { _ = ioctl(0, syscall.TCSETS, unsafe.Pointer(&was)) }()
		_ = ioctl(0, syscall.TIOCGWINSZ, unsafe.Pointer(&size))
	}
	_ = ioctl(master.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&size))

	runtime.LockOSThread() // The program ends with the thread that started it.
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = slave.Close()
	end := sync.OnceFunc(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		time.AfterFunc(grace, func() {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // and what it started in this terminal
			_ = master.Close()
		})
	})

	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGWINCH, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		for s := range signals {
			if s == syscall.SIGWINCH {
				_ = ioctl(0, syscall.TIOCGWINSZ, unsafe.Pointer(&size))
				_ = ioctl(master.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&size))
				continue
			}
			end()
		}
	}()
	go func() { _, _ = io.Copy(master, os.Stdin) }()
	go func() { _, _ = io.Copy(master, line); end() }()
	_, _ = io.Copy(io.MultiWriter(log, os.Stdout), master) // until nobody has the terminal open any more, or the window is gone
	end()
	return cmd.Wait()
}

type winsize struct{ Row, Col, X, Y uint16 }

func ioctl(fd uintptr, req uint, arg unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(req), uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}

func terminal(fd uintptr) bool {
	var t syscall.Termios
	return ioctl(fd, syscall.TCGETS, unsafe.Pointer(&t)) == nil
}

// raw has a terminal hand on every key as it is, and returns how it was before.
func raw(fd uintptr) (syscall.Termios, error) {
	var was syscall.Termios
	if err := ioctl(fd, syscall.TCGETS, unsafe.Pointer(&was)); err != nil {
		return was, err
	}
	t := was
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	t.Oflag &^= syscall.OPOST
	t.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	t.Cflag = t.Cflag&^(syscall.CSIZE|syscall.PARENB) | syscall.CS8
	t.Cc[syscall.VMIN], t.Cc[syscall.VTIME] = 1, 0
	return was, ioctl(fd, syscall.TCSETS, unsafe.Pointer(&t))
}

func openPTY() (master, slave *os.File, err error) {
	if master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0); err != nil {
		return nil, nil, err
	}
	var locked, n int32
	err = errors.Join(ioctl(master.Fd(), syscall.TIOCSPTLCK, unsafe.Pointer(&locked)), ioctl(master.Fd(), syscall.TIOCGPTN, unsafe.Pointer(&n)))
	if err == nil {
		slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	}
	if err != nil {
		_ = master.Close()
		return nil, nil, fmt.Errorf("make a pseudo-terminal: %w", err)
	}
	return master, slave, nil
}
