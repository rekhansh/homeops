package reconciler

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PortBridge exposes a local-only container port on a non-loopback network interface.
type PortBridge interface {
	Ensure(appID, lanIP string, port int) error
	HasActive(appID string) bool
	Stop(appID string)
	Close()
}

type bridgeEntry struct {
	listenAddr string
	targetAddr string
	ln         net.Listener
	done       chan struct{}
}

// LANBridge forwards private Wi-Fi/LAN IP traffic to localhost-only container ports (such as Podman on Windows).
type LANBridge struct {
	mu      sync.Mutex
	entries map[string]*bridgeEntry
}

func newLANBridge() *LANBridge {
	return &LANBridge{entries: make(map[string]*bridgeEntry)}
}

// Ensure guarantees a TCP forwarder from lanIP:port to 127.0.0.1:port unless lanIP:port is already served.
func (b *LANBridge) Ensure(appID, lanIP string, port int) error {
	if b == nil || appID == "" || lanIP == "" || port <= 0 {
		return nil
	}
	listenAddr := net.JoinHostPort(lanIP, strconv.Itoa(port))
	targetAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	b.mu.Lock()
	if cur, ok := b.entries[appID]; ok {
		if cur.listenAddr == listenAddr && cur.targetAddr == targetAddr {
			b.mu.Unlock()
			return nil
		}
		b.stopLocked(appID)
	}
	b.mu.Unlock()

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		// If the container runtime (e.g. Docker 0.0.0.0:port) already bound the address, no bridge is needed.
		if probeConn, dialErr := net.DialTimeout("tcp", listenAddr, 400*time.Millisecond); dialErr == nil {
			_ = probeConn.Close()
			return nil
		}
		if isAddrInUse(err) {
			return nil
		}
		return fmt.Errorf("expose Wi-Fi LAN port %s: %w", listenAddr, err)
	}

	entry := &bridgeEntry{
		listenAddr: listenAddr,
		targetAddr: targetAddr,
		ln:         ln,
		done:       make(chan struct{}),
	}

	b.mu.Lock()
	b.entries[appID] = entry
	b.mu.Unlock()

	go serveBridge(entry)
	return nil
}

// HasActive returns true when homeopsd owns an active LAN TCP bridge for appID.
func (b *LANBridge) HasActive(appID string) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.entries[appID]
	return ok
}

// Stop closes any active LAN TCP forwarder for appID.
func (b *LANBridge) Stop(appID string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopLocked(appID)
}

// Close shuts down all active LAN TCP bridges cleanly.
func (b *LANBridge) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for id := range b.entries {
		b.stopLocked(id)
	}
}

func (b *LANBridge) stopLocked(appID string) {
	entry, ok := b.entries[appID]
	if !ok {
		return
	}
	delete(b.entries, appID)
	close(entry.done)
	_ = entry.ln.Close()
}

func serveBridge(entry *bridgeEntry) {
	for {
		src, err := entry.ln.Accept()
		if err != nil {
			select {
			case <-entry.done:
				return
			default:
				return
			}
		}
		go proxyConn(src, entry.targetAddr)
	}
}

func proxyConn(src net.Conn, targetAddr string) {
	dst, err := net.DialTimeout("tcp", targetAddr, 3*time.Second)
	if err != nil {
		_ = src.Close()
		return
	}
	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			_ = src.Close()
			_ = dst.Close()
		})
	}
	go func() {
		_, _ = io.Copy(dst, src)
		closeBoth()
	}()
	_, _ = io.Copy(src, dst)
	closeBoth()
}

func isAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "only one usage of each socket address")
}
