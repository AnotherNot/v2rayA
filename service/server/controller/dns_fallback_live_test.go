package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
)

type liveLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *liveLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *liveLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func liveDNSServer(t *testing.T, rcode int, answer string) (string, *atomic.Int32) {
	t.Helper()
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	queries := new(atomic.Int32)
	server := &dns.Server{PacketConn: packet, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, request *dns.Msg) {
		queries.Add(1)
		reply := new(dns.Msg).SetReply(request)
		reply.Rcode = rcode
		if answer != "" && request.Question[0].Qtype == dns.TypeA {
			reply.Answer = []dns.RR{&dns.A{
				Hdr: dns.RR_Header{Name: request.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 1},
				A:   net.ParseIP(answer),
			}}
		}
		_ = w.WriteMsg(reply)
	})}
	ready := make(chan struct{})
	server.NotifyStartedFunc = func() { close(ready) }
	go func() { _ = server.ActivateAndServe() }()
	<-ready
	t.Cleanup(func() { _ = server.Shutdown() })
	return packet.LocalAddr().String(), queries
}

func writeLiveDNSConfig(t *testing.T, assets, systemAddr, fallbackAddr string) (string, string) {
	t.Helper()
	dnsPort := freeTCPPort(t)
	listenAddr := fmt.Sprintf("127.0.0.1:%d", dnsPort)
	xrayPort := freeTCPPort(t)
	module := map[string]any{
		"listener": map[string]any{
			"listen_addr": listenAddr,
			"timeout":     2,
		},
		"cache": map[string]any{"enabled": false},
		"upstreams": []map[string]any{
			{"id": "bootstrap-upstream", "addr": "bootstrap.test:53", "protocol": "udp"},
		},
		"bootstrap":              []string{"bootstrap.test"},
		"bootstrap_dns":          []string{systemAddr},
		"bootstrap_fallback_dns": []string{fallbackAddr},
	}
	config := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{
			{"listen": "127.0.0.1", "port": xrayPort, "protocol": "socks", "settings": map[string]any{"udp": true, "auth": "noauth"}},
		},
		"outbounds":  []map[string]any{{"protocol": "freedom", "tag": "direct"}},
		"dns_module": module,
	}
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path, listenAddr
}

func startLiveCoreWithDNS(t *testing.T, bin, configPath, listenAddr, assets string) *liveLogBuffer {
	t.Helper()
	cmd := exec.Command(bin, "run", "-c", configPath)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+assets)
	logs := &liveLogBuffer{}
	cmd.Stdout = logs
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
	})
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("core exited before DNS listener was ready: %v\n%s", err, logs.String())
		default:
		}
		conn, err := net.DialTimeout("tcp", listenAddr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return logs
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("DNS listener %s did not become ready; logs:\n%s", listenAddr, logs.String())
	return logs
}

func TestLiveDNSBootstrapDoesNotLeakAfterSystemResponse(t *testing.T) {
	cfg := requireLiveCore(t)
	t.Run("NXDOMAIN suppresses public fallback", func(t *testing.T) {
		systemAddr, systemQueries := liveDNSServer(t, dns.RcodeNameError, "")
		fallbackAddr, fallbackQueries := liveDNSServer(t, dns.RcodeSuccess, "127.0.0.1")
		configPath, listenAddr := writeLiveDNSConfig(t, cfg.assets, systemAddr, fallbackAddr)
		startLiveCoreWithDNS(t, cfg.bin, configPath, listenAddr, cfg.assets)
		if got := systemQueries.Load(); got == 0 {
			t.Fatal("system DNS was not queried for bootstrap")
		}
		if got := fallbackQueries.Load(); got != 0 {
			t.Fatalf("public fallback was queried %d times after NXDOMAIN; want 0", got)
		}
	})

	t.Run("system mode never has a fallback address", func(t *testing.T) {
		systemAddr, systemQueries := liveDNSServer(t, dns.RcodeNameError, "")
		fallbackAddr, fallbackQueries := liveDNSServer(t, dns.RcodeSuccess, "127.0.0.1")
		configPath, listenAddr := writeLiveDNSConfig(t, cfg.assets, systemAddr, fallbackAddr)
		data, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.Replace(data, []byte(`"bootstrap_fallback_dns":[`+quoteJSON(fallbackAddr)+`]`), []byte(`"bootstrap_fallback_dns":[]`), 1)
		if err := os.WriteFile(configPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		startLiveCoreWithDNS(t, cfg.bin, configPath, listenAddr, cfg.assets)
		if systemQueries.Load() == 0 {
			t.Fatal("system DNS was not queried for bootstrap")
		}
		if fallbackQueries.Load() != 0 {
			t.Fatalf("system mode queried fallback %d times; want 0", fallbackQueries.Load())
		}
	})
}
