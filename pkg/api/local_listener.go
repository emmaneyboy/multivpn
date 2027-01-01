package api

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"example.com/dnstt-go/internal/auth"
	"example.com/dnstt-go/internal/protocol"
)

const (
	maxLocalConns   = 512
	localCopyBuffer = 32 * 1024
)

type localListener struct {
	ln      net.Listener
	session protocol.Session
	authCfg auth.Config
	logf    func(format string, args ...interface{})

	closed chan struct{}
	once   sync.Once

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	active atomic.Int64
	wg     sync.WaitGroup
	sem    chan struct{}
}

func newLocalListener(ln net.Listener, sess protocol.Session, authCfg auth.Config, logf func(string, ...interface{})) *localListener {
	return &localListener{
		ln:      ln,
		session: sess,
		authCfg: authCfg,
		logf:    logf,
		closed:  make(chan struct{}),
		conns:   make(map[net.Conn]struct{}),
		sem:     make(chan struct{}, maxLocalConns),
	}
}

func (l *localListener) Active() int {
	return int(l.active.Load())
}

func (l *localListener) serve() {
	for {
		local, err := l.ln.Accept()
		if err != nil {
			select {
			case <-l.closed:
				return
			default:
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Temporary() {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			return
		}
		select {
		case <-l.closed:
			_ = local.Close()
			return
		case l.sem <- struct{}{}:
		}
		l.wg.Add(1)
		go func() {
			defer l.wg.Done()
			defer func() { <-l.sem }()
			l.handle(local)
		}()
	}
}

func (l *localListener) track(c net.Conn, add bool) {
	l.mu.Lock()
	if add {
		l.conns[c] = struct{}{}
	} else {
		delete(l.conns, c)
	}
	l.mu.Unlock()
}

func (l *localListener) handle(local net.Conn) {
	stream, err := l.session.OpenStream()
	if err != nil {
		_ = local.Close()
		if l.logf != nil {
			l.logf("local forwarder: open stream: %v", err)
		}
		return
	}
	l.track(local, true)
	l.track(stream, true)
	if l.authCfg.Enabled() {
		ctx, cancel := context.WithCancel(context.Background())
		stopClose := make(chan struct{})
		go func() {
			select {
			case <-l.closed:
				cancel()
			case <-stopClose:
			}
		}()
		err := auth.AuthenticateStream(ctx, stream, l.authCfg)
		close(stopClose)
		cancel()
		if err != nil {
			l.track(local, false)
			l.track(stream, false)
			_ = stream.Close()
			_ = local.Close()
			if l.logf != nil {
				l.logf("local forwarder: stream auth failed (%s): %v", l.authCfg.RedactedString(), err)
			}
			return
		}
	}
	l.active.Add(1)
	defer func() {
		l.active.Add(-1)
		l.track(local, false)
		l.track(stream, false)
		_ = stream.Close()
		_ = local.Close()
	}()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.CopyBuffer(stream, local, make([]byte, localCopyBuffer))
		if cw, ok := stream.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.CopyBuffer(local, stream, make([]byte, localCopyBuffer))
		if cw, ok := local.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	wg.Wait()
}

func (l *localListener) Close() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		close(l.closed)
		_ = l.ln.Close()
		l.mu.Lock()
		conns := make([]net.Conn, 0, len(l.conns))
		for c := range l.conns {
			conns = append(conns, c)
		}
		l.mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
		l.wg.Wait()
	})
}
