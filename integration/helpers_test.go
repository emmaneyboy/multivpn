package integration_test

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"www.bamsoftware.com/git/dnstt.git/noise"
)

var (
	buildOnce sync.Once
	buildErr  error
	serverBin string
	clientBin string
	repoRoot  string
)

func findRepoRoot(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot determine source file")
	}
	return filepath.Dir(filepath.Dir(file))
}

func ensureBuilt(t testing.TB) {
	t.Helper()
	buildOnce.Do(func() {
		repoRoot = findRepoRoot(t)
		binDir, err := os.MkdirTemp("", "dnstt-go-testbin-")
		if err != nil {
			buildErr = err
			return
		}
		suffix := ""
		if runtime.GOOS == "windows" {
			suffix = ".exe"
		}
		serverBin = filepath.Join(binDir, "dnstt-server"+suffix)
		clientBin = filepath.Join(binDir, "dnstt-client"+suffix)
		upstreamRoot := filepath.Join(repoRoot, "third_party", "dnstt")
		build := func(dir, pkg, out string) error {
			cmd := exec.Command("go", "build", "-o", out, pkg)
			cmd.Dir = dir
			outBytes, err := cmd.CombinedOutput()
			if err != nil {
				return fmt.Errorf("go build %s in %s: %v\n%s", pkg, dir, err, outBytes)
			}
			return nil
		}
		// These are the unmodified upstream server and client binaries,
		// built exactly as upstream documents.
		if err := build(filepath.Join(upstreamRoot, "dnstt-server"), ".", serverBin); err != nil {
			buildErr = err
			return
		}
		if err := build(filepath.Join(upstreamRoot, "dnstt-client"), ".", clientBin); err != nil {
			buildErr = err
			return
		}
	})
	if buildErr != nil {
		t.Fatalf("building upstream binaries: %v", buildErr)
	}
}

func freeUDPAddr(t testing.TB) string {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	addr := pc.LocalAddr().String()
	_ = pc.Close()
	return addr
}

func freeTCPAddr(t testing.TB) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

type echoServer struct {
	ln    net.Listener
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	wg    sync.WaitGroup
}

func startEchoServer(t testing.TB) *echoServer {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	e := &echoServer{ln: ln, conns: make(map[net.Conn]struct{})}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			e.mu.Lock()
			e.conns[c] = struct{}{}
			e.mu.Unlock()
			e.wg.Add(1)
			go func() {
				defer e.wg.Done()
				defer func() {
					e.mu.Lock()
					delete(e.conns, c)
					e.mu.Unlock()
					_ = c.Close()
				}()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	t.Cleanup(func() {
		start := time.Now()
		e.Close()
		t.Logf("echo cleanup took %v", time.Since(start))
	})
	return e
}

func (e *echoServer) Addr() string { return e.ln.Addr().String() }

func (e *echoServer) Close() {
	_ = e.ln.Close()
	e.mu.Lock()
	for c := range e.conns {
		_ = c.Close()
	}
	e.mu.Unlock()
	e.wg.Wait()
}

type upstreamServer struct {
	udpAddr  string
	domain   string
	privHex  string
	pubHex   string
	upstream string
	cmd      *exec.Cmd
	logMu    sync.Mutex
	logBuf   bytes.Buffer
	waitOnce sync.Once
	done     chan struct{}
}

func (s *upstreamServer) logText() string {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	return s.logBuf.String()
}

func (s *upstreamServer) wait() {
	s.waitOnce.Do(func() {
		<-s.done
	})
}

func startUpstreamServer(t testing.TB, echoAddr string) *upstreamServer {
	t.Helper()
	ensureBuilt(t)
	privkey, err := noise.GeneratePrivkey()
	if err != nil {
		t.Fatal(err)
	}
	pubkey := noise.PubkeyFromPrivkey(privkey)
	udpAddr := freeUDPAddr(t)
	domain := "t.example.com"
	s := &upstreamServer{
		udpAddr:  udpAddr,
		domain:   domain,
		privHex:  noise.EncodeKey(privkey),
		pubHex:   noise.EncodeKey(pubkey),
		upstream: echoAddr,
		done:     make(chan struct{}),
	}
	// Unmodified upstream server, invoked with its documented CLI flags.
	cmd := exec.Command(serverBin, "-udp", udpAddr, "-privkey", s.privHex, domain, echoAddr)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s.cmd = cmd
	ready := make(chan struct{})
	go func() {
		defer close(s.done)
		scanner := bufio.NewScanner(stderr)
		signaled := false
		for scanner.Scan() {
			line := scanner.Text()
			s.logMu.Lock()
			s.logBuf.WriteString(line)
			s.logBuf.WriteByte('\n')
			s.logMu.Unlock()
			if !signaled && strings.Contains(line, "effective MTU") {
				signaled = true
				close(ready)
			}
		}
		_ = cmd.Wait()
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		s.wait()
		t.Fatalf("upstream server did not start:\n%s", s.logText())
	}
	t.Cleanup(func() {
		start := time.Now()
		_ = cmd.Process.Kill()
		s.wait()
		t.Logf("server cleanup took %v", time.Since(start))
	})
	return s
}

// startUpstreamServerAt starts the unmodified server on a specific UDP address
// (used by DoH/DoT proxy-based transport tests if needed).
func waitTCP(t testing.TB, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("TCP endpoint %s did not become ready", addr)
}
