package controller

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"github.com/v2rayA/v2rayA/conf"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/serverObj"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
	"google.golang.org/protobuf/proto"
)

// localProxy is a minimal SOCKS5 server that records the requested target and
// answers every HTTP request with a marker, standing in for a real proxy node.
type localProxy struct {
	listener net.Listener
	port     int
	marker   string
	mu       sync.Mutex
	targets  []string
}

func startLocalProxy(t *testing.T, marker string) *localProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &localProxy{listener: ln, port: ln.Addr().(*net.TCPAddr).Port, marker: marker}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go p.serve(conn)
		}
	}()
	return p
}

func (p *localProxy) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)
	head := make([]byte, 2)
	if _, err := io.ReadFull(br, head); err != nil || head[0] != 5 {
		return
	}
	methods := make([]byte, int(head[1]))
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return
	}
	req := make([]byte, 4)
	if _, err := io.ReadFull(br, req); err != nil || req[0] != 5 || req[1] != 1 {
		return
	}
	var host string
	switch req[3] {
	case 1:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(br, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	case 3:
		l := make([]byte, 1)
		if _, err := io.ReadFull(br, l); err != nil {
			return
		}
		name := make([]byte, int(l[0]))
		if _, err := io.ReadFull(br, name); err != nil {
			return
		}
		host = string(name)
	case 4:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(br, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	default:
		return
	}
	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(br, portBytes); err != nil {
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(portBytes))))
	p.mu.Lock()
	p.targets = append(p.targets, target)
	p.mu.Unlock()
	if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	_, _ = http.ReadRequest(br)
	body := "proxied-by-" + p.marker
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
}

// fetchThroughSocks connects to a local SOCKS5 inbound and requests host:80.
func fetchThroughSocks(port int, host string, timeout time.Duration) (string, error) {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		return "", err
	}
	greeting := make([]byte, 2)
	if _, err := io.ReadFull(conn, greeting); err != nil {
		return "", err
	}
	if greeting[0] != 5 || greeting[1] != 0 {
		return "", fmt.Errorf("socks greeting %v", greeting)
	}
	req := append([]byte{5, 1, 0, 3, byte(len(host))}, []byte(host)...)
	req = append(req, 0, 80)
	if _, err := conn.Write(req); err != nil {
		return "", err
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return "", err
	}
	if reply[0] != 5 || reply[1] != 0 {
		return "", fmt.Errorf("socks reply %v", reply)
	}
	var skip int
	switch reply[3] {
	case 1:
		skip = 4 + 2
	case 3:
		l := make([]byte, 1)
		if _, err := io.ReadFull(conn, l); err != nil {
			return "", err
		}
		skip = int(l[0]) + 2
	case 4:
		skip = 16 + 2
	default:
		return "", fmt.Errorf("socks address type %d", reply[3])
	}
	if _, err := io.ReadFull(conn, make([]byte, skip)); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host); err != nil {
		return "", err
	}
	body, err := io.ReadAll(io.LimitReader(conn, 4096))
	if err != nil {
		return string(body), err
	}
	return string(body), nil
}

// freeTCPPort reserves a loopback port for a core inbound by listening on :0
// and closing before the core starts. The core reads its listen ports from the
// database and binds them itself, so a pre-bound listener cannot be handed over.
// The remaining check-then-bind window is bounded to the gap between this close
// and the core's bind; it affects only opt-in live runs, whose startup fails
// loudly if another process takes the port.
func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// liveAssetsSynthetic selects the in-repo fixture generator instead of a
// directory on disk. Everything the generated geo files name is reserved
// (.test, TEST-NET), so a live run never needs downloads or real hosts.
const liveAssetsSynthetic = "synthetic"

type liveCoreConfig struct {
	bin    string
	assets string
}

// liveCoreGate is the whole env contract of the opt-in live tests: both
// variables are required, and an empty one returns the skip reason before any
// database, core process or socket is touched.
func liveCoreGate() (liveCoreConfig, string) {
	bin := os.Getenv("V2RAYA_V2RAY_BIN")
	if bin == "" {
		return liveCoreConfig{}, "set V2RAYA_V2RAY_BIN to run real-core tests"
	}
	assets := os.Getenv("V2RAYA_TEST_ASSETS")
	if assets == "" {
		return liveCoreConfig{}, "set V2RAYA_TEST_ASSETS to run real-core tests (use \"synthetic\" for the in-repo fixture)"
	}
	return liveCoreConfig{bin: bin, assets: assets}, ""
}

func requireLiveCore(t *testing.T) liveCoreConfig {
	t.Helper()
	cfg, reason := liveCoreGate()
	if reason != "" {
		t.Skip(reason)
	}
	if cfg.assets == liveAssetsSynthetic {
		cfg.assets = writeSyntheticAssets(t)
		return cfg
	}
	if info, err := os.Stat(cfg.assets); err != nil || !info.IsDir() {
		t.Fatalf("V2RAYA_TEST_ASSETS=%q is not a directory", cfg.assets)
	}
	return cfg
}

func writeProtoFile(t *testing.T, path string, msg proto.Message) {
	t.Helper()
	raw, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func syntheticCIDR(t *testing.T, addr string, prefix uint32) *routercommon.CIDR {
	t.Helper()
	ip := net.ParseIP(addr)
	if ip == nil {
		t.Fatalf("synthetic CIDR address %q is not an IP", addr)
	}
	if v4 := ip.To4(); v4 != nil {
		return &routercommon.CIDR{Ip: v4, Prefix: prefix}
	}
	return &routercommon.CIDR{Ip: ip.To16(), Prefix: prefix}
}

// writeSyntheticAssets writes the minimum geo database the live tests route
// through: GEOLOCATION-!CN, GOOGLE, CN, GFW and GREATFIRE in geosite.dat and
// LoyalsoldierSite.dat (blocklist mode reads asset.BlocklistAsset), and
// PRIVATE, CN, HK and MO in geoip.dat. The names and networks are reserved, so
// no real host or provider data is needed to run the tests.
func writeSyntheticAssets(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	site := &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "GEOLOCATION-!CN", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "foreign.test"},
			{Type: routercommon.Domain_RootDomain, Value: "google.test"},
		}},
		{CountryCode: "GOOGLE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "google.test"},
		}},
		{CountryCode: "CN", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "cn.test"},
		}},
		{CountryCode: "GFW", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "foreign.test"},
		}},
		{CountryCode: "GREATFIRE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "foreign.test"},
		}},
	}}
	geoip := &routercommon.GeoIPList{Entry: []*routercommon.GeoIP{
		{CountryCode: "PRIVATE", Cidr: []*routercommon.CIDR{
			syntheticCIDR(t, "127.0.0.0", 8),
			syntheticCIDR(t, "10.0.0.0", 8),
			syntheticCIDR(t, "192.168.0.0", 16),
		}},
		{CountryCode: "CN", Cidr: []*routercommon.CIDR{syntheticCIDR(t, "198.51.100.0", 24)}},
		{CountryCode: "HK", Cidr: []*routercommon.CIDR{syntheticCIDR(t, "203.0.113.0", 24)}},
		{CountryCode: "MO", Cidr: []*routercommon.CIDR{syntheticCIDR(t, "192.0.2.0", 24)}},
	}}
	writeProtoFile(t, filepath.Join(dir, "geosite.dat"), site)
	writeProtoFile(t, filepath.Join(dir, "LoyalsoldierSite.dat"), site)
	writeProtoFile(t, filepath.Join(dir, "geoip.dat"), geoip)
	return dir
}

type liveFixture struct {
	rulePort int
	proxyA   *localProxy
	proxyB   *localProxy
}

func setupLiveFixture(t *testing.T, cfg liveCoreConfig, mode configure.RulePortMode, customInbound bool) *liveFixture {
	t.Helper()
	assets := cfg.assets
	t.Setenv("XRAY_LOCATION_ASSET", assets)
	withSetupDatabase(t)
	env := conf.GetEnvironmentConfig()
	previous := *env
	t.Cleanup(func() {
		v2ray.ProcessManager.Stop(true)
		*env = previous
	})
	env.V2rayBin = cfg.bin
	env.V2rayAssetsDirectory = assets
	env.Lite = true
	env.CoreHook = ""
	env.CoreStartupTimeout = 10
	v2ray.ProcessManager.Stop(true)

	setting := configure.NewSetting()
	setting.RulePortMode = mode
	setting.Transparent = configure.TransparentClose
	setting.DnsMode = configure.DnsModeOff
	setting.DnsHijack = configure.No
	setting.IpForward = false
	setting.PortSharing = false
	setting.LogLevel = "warn"
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	rulePort := freeTCPPort(t)
	ports := configure.GetPortsNotNil()
	ports.Socks5 = 0
	ports.Http = 0
	ports.Socks5WithPac = rulePort
	ports.HttpWithPac = 0
	ports.Vmess = 0
	ports.Api = configure.ApiPort{Port: 0}
	if err := configure.SetPorts(ports); err != nil {
		t.Fatal(err)
	}

	f := &liveFixture{rulePort: rulePort, proxyA: startLocalProxy(t, "A"), proxyB: startLocalProxy(t, "B")}
	if err := configure.AppendServers([]*configure.ServerRaw{
		{ServerObj: &serverObj.SOCKS{Name: "nodeA", Server: "127.0.0.1", Port: f.proxyA.port, Protocol: "socks5"}},
		{ServerObj: &serverObj.SOCKS{Name: "nodeB", Server: "127.0.0.1", Port: f.proxyB.port, Protocol: "socks5"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := configure.AddOutbound("other"); err != nil {
		t.Fatal(err)
	}
	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 2, Outbound: "other"}); err != nil {
		t.Fatal(err)
	}
	if customInbound {
		if err := configure.AddOutbound("work"); err != nil {
			t.Fatal(err)
		}
		if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "work"}); err != nil {
			t.Fatal(err)
		}
		customPort := freeTCPPort(t)
		if err := configure.SetCustomInbounds([]configure.CustomInbound{{
			Tag: "work-in", Protocol: "socks", Port: customPort, Outbound: "work", OutboundType: "direct",
		}}); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "proxy"}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func startLiveCore(t *testing.T) {
	t.Helper()
	if err := v2ray.UpdateV2RayConfig(); err != nil {
		t.Fatalf("start core: %v", err)
	}
	if !v2ray.ProcessManager.Running() {
		t.Fatal("core is not running after UpdateV2RayConfig")
	}
}

func putRemoveLast(t *testing.T, outbound string) string {
	t.Helper()
	recorder := putOutboundConnections(t, `{"outbound":"`+outbound+`","touches":[]}`)
	code, _ := codeOf(t, recorder)
	if code == "SUCCESS" {
		return string(code)
	}
	return string(code) + ": " + responseMessage(t, recorder)
}

func customInboundPort(t *testing.T) int {
	t.Helper()
	for _, ci := range configure.GetCustomInbounds() {
		if ci.Tag == "work-in" {
			return ci.Port
		}
	}
	t.Fatal("custom inbound work-in not found")
	return 0
}

func logTraffic(t *testing.T, label string, port int, host string) string {
	t.Helper()
	body, err := fetchThroughSocks(port, host, 3*time.Second)
	got := body
	if err != nil {
		got = "ERR: " + err.Error()
	}
	if strings.Contains(body, "proxied-by-") {
		got = strings.TrimSpace(body)
	} else if err == nil && body == "" {
		got = "EOF/dropped"
	}
	t.Logf("%s via %s -> %s", label, host, got)
	return got
}

func TestLiveGateRequiresBothEnvVars(t *testing.T) {
	t.Setenv("V2RAYA_V2RAY_BIN", "")
	t.Setenv("V2RAYA_TEST_ASSETS", "")
	if _, reason := liveCoreGate(); !strings.Contains(reason, "V2RAYA_V2RAY_BIN") {
		t.Fatalf("missing V2RAYA_V2RAY_BIN gave reason %q", reason)
	}
	t.Setenv("V2RAYA_V2RAY_BIN", "/nonexistent/v2raya_core")
	if _, reason := liveCoreGate(); !strings.Contains(reason, "V2RAYA_TEST_ASSETS") {
		t.Fatalf("missing V2RAYA_TEST_ASSETS gave reason %q", reason)
	}
	t.Setenv("V2RAYA_TEST_ASSETS", liveAssetsSynthetic)
	cfg, reason := liveCoreGate()
	if reason != "" || cfg.bin != "/nonexistent/v2raya_core" || cfg.assets != liveAssetsSynthetic {
		t.Fatalf("both env vars set gave cfg=%+v reason=%q", cfg, reason)
	}
}

// TestLiveTestsSkipWithoutEnvVars runs the live test entry points in a child
// test binary with a gate missing and checks the skip banner. The gate runs
// before setupLiveFixture, so a skipped test opens no database, starts no core
// and binds no socket.
func TestLiveTestsSkipWithoutEnvVars(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setBin bool
		reason string
	}{
		{"TestLiveRefusedEmptyGroupCustomInbound", false, "set V2RAYA_V2RAY_BIN to run real-core tests"},
		{"TestLiveRefusedEmptyDefaultProxy", false, "set V2RAYA_V2RAY_BIN to run real-core tests"},
		{"TestLiveRefusedEmptyGroupCustomInbound", true, "set V2RAYA_TEST_ASSETS to run real-core tests"},
		{"TestLiveRefusedEmptyDefaultProxy", true, "set V2RAYA_TEST_ASSETS to run real-core tests"},
	} {
		label := tc.name
		if tc.setBin {
			label += "/bin-set-assets-missing"
		}
		t.Run(label, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^"+tc.name+"$", "-test.v")
			env := make([]string, 0, len(os.Environ())+1)
			for _, kv := range os.Environ() {
				key := strings.SplitN(kv, "=", 2)[0]
				if key == "V2RAYA_V2RAY_BIN" || key == "V2RAYA_TEST_ASSETS" {
					continue
				}
				env = append(env, kv)
			}
			if tc.setBin {
				env = append(env, "V2RAYA_V2RAY_BIN=/nonexistent/v2raya_core")
			}
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("child test failed: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), "--- SKIP: "+tc.name) || !strings.Contains(string(out), tc.reason) {
				t.Fatalf("child output lacks skip banner %q or reason %q:\n%s", tc.name, tc.reason, out)
			}
		})
	}
}

func TestSyntheticLiveAssetsUseReservedNames(t *testing.T) {
	dir := writeSyntheticAssets(t)
	siteFiles := map[string][]byte{}
	for _, name := range []string{"geosite.dat", "LoyalsoldierSite.dat"} {
		siteRaw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		siteFiles[name] = siteRaw
		var site routercommon.GeoSiteList
		if err := proto.Unmarshal(siteRaw, &site); err != nil {
			t.Fatal(err)
		}
		siteTags := make(map[string]bool)
		for _, entry := range site.Entry {
			siteTags[entry.CountryCode] = true
			for _, domain := range entry.Domain {
				if !strings.HasSuffix(domain.Value, ".test") {
					t.Fatalf("synthetic %s entry %s names non-reserved domain %q", name, entry.CountryCode, domain.Value)
				}
			}
		}
		for _, tag := range []string{"GEOLOCATION-!CN", "GOOGLE", "CN", "GFW", "GREATFIRE"} {
			if !siteTags[tag] {
				t.Fatalf("synthetic %s lacks tag %s: %v", name, tag, siteTags)
			}
		}
	}
	if string(siteFiles["geosite.dat"]) != string(siteFiles["LoyalsoldierSite.dat"]) {
		t.Fatal("synthetic geosite.dat and LoyalsoldierSite.dat bytes differ")
	}
	ipRaw, err := os.ReadFile(filepath.Join(dir, "geoip.dat"))
	if err != nil {
		t.Fatal(err)
	}
	var geoip routercommon.GeoIPList
	if err := proto.Unmarshal(ipRaw, &geoip); err != nil {
		t.Fatal(err)
	}
	ipTags := make(map[string]bool)
	for _, entry := range geoip.Entry {
		ipTags[entry.CountryCode] = true
		if len(entry.Cidr) == 0 {
			t.Fatalf("synthetic geoip entry %s has no CIDR", entry.CountryCode)
		}
	}
	for _, tag := range []string{"PRIVATE", "CN", "HK", "MO"} {
		if !ipTags[tag] {
			t.Fatalf("synthetic geoip.dat lacks tag %s: %v", tag, ipTags)
		}
	}
}

func TestLiveRefusedEmptyGroupCustomInbound(t *testing.T) {
	cfg := requireLiveCore(t)
	for _, stopped := range []bool{false, true} {
		t.Run(fmt.Sprintf("core-previously-stopped=%v", stopped), func(t *testing.T) {
			f := setupLiveFixture(t, cfg, configure.AllowlistMode, true)
			startLiveCore(t)
			customPort := customInboundPort(t)
			if got := logTraffic(t, "baseline-work", customPort, "target.test"); !strings.Contains(got, "proxied-by-A") {
				t.Fatalf("baseline custom inbound traffic = %q, want via A", got)
			}
			if stopped {
				v2ray.ProcessManager.Stop(true)
				if v2ray.ProcessManager.Running() {
					t.Fatal("core still running after Stop")
				}
			}
			code := putRemoveLast(t, "work")
			t.Logf("PUT remove work last member (stopped=%v): %s; running=%v; work members=%v",
				stopped, code, v2ray.ProcessManager.Running(), configure.GetConnectedServersByOutbound("work"))
			if !strings.HasPrefix(code, "FAIL") || !strings.Contains(code, "work-in") {
				t.Fatalf("PUT removing work was not refused with its bound inbound: %s", code)
			}
			if got := configure.GetConnectedServersByOutbound("work"); got == nil || got.Len() != 1 {
				t.Fatalf("work membership changed after refusal: %+v", got)
			}
			if got := configure.GetConnectedServersByOutbound("other"); got == nil || got.Len() != 1 {
				t.Fatalf("other group changed: %+v", got)
			}
			if stopped {
				if v2ray.ProcessManager.Running() {
					t.Fatal("stopped core started during PUT")
				}
				startLiveCore(t)
			} else if !v2ray.ProcessManager.Running() {
				t.Fatal("running core stopped after PUT")
			}
			if got := logTraffic(t, "custom-inbound-kept-work", customPort, "target.test"); !strings.Contains(got, "proxied-by-A") {
				t.Fatalf("custom inbound traffic after refusal = %q, want via A", got)
			}
			if got := logTraffic(t, "other-group-alive", f.rulePort, "foreign.test"); !strings.Contains(got, "proxied-by-B") {
				t.Fatalf("other group traffic = %q, want via B", got)
			}
		})
	}
}

func TestLiveRefusedEmptyDefaultProxy(t *testing.T) {
	cfg := requireLiveCore(t)
	for _, mode := range []configure.RulePortMode{configure.AllowlistMode, configure.BlocklistMode} {
		for _, stopped := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stopped=%v", mode, stopped), func(t *testing.T) {
				f := setupLiveFixture(t, cfg, mode, false)
				startLiveCore(t)
				target := "foreign.test"
				if mode == configure.AllowlistMode {
					if got := logTraffic(t, "baseline-proxy", f.rulePort, "google.test"); !strings.Contains(got, "proxied-by-A") {
						t.Fatalf("baseline google traffic = %q, want via A", got)
					}
				}
				if got := logTraffic(t, "baseline-proxy", f.rulePort, target); !strings.Contains(got, "proxied-by-A") {
					t.Fatalf("baseline %s traffic = %q, want via A", target, got)
				}
				if stopped {
					v2ray.ProcessManager.Stop(true)
					if v2ray.ProcessManager.Running() {
						t.Fatal("core still running after Stop")
					}
				}
				code := putRemoveLast(t, "proxy")
				t.Logf("PUT remove proxy last member mode=%s (stopped=%v): %s; running=%v; proxy members=%v",
					mode, stopped, code, v2ray.ProcessManager.Running(), configure.GetConnectedServersByOutbound("proxy"))
				if !strings.HasPrefix(code, "FAIL") || !strings.Contains(code, string(mode)) {
					t.Fatalf("PUT removing proxy was not refused by active mode: %s", code)
				}
				if got := configure.GetConnectedServersByOutbound("proxy"); got == nil || got.Len() != 1 {
					t.Fatalf("proxy membership changed after refusal: %+v", got)
				}
				if got := configure.GetConnectedServersByOutbound("other"); got == nil || got.Len() != 1 {
					t.Fatalf("other group changed: %+v", got)
				}
				if stopped {
					if v2ray.ProcessManager.Running() {
						t.Fatal("stopped core started during PUT")
					}
					startLiveCore(t)
				} else if !v2ray.ProcessManager.Running() {
					t.Fatal("running core stopped after PUT")
				}
				if mode == configure.AllowlistMode {
					if got := logTraffic(t, "allowlist-google", f.rulePort, "google.test"); !strings.Contains(got, "proxied-by-A") {
						t.Fatalf("allowlist google traffic after refusal = %q, want via A", got)
					}
				}
				if got := logTraffic(t, "proxy-traffic", f.rulePort, target); !strings.Contains(got, "proxied-by-A") {
					t.Fatalf("%s traffic after refusal = %q, want via A", target, got)
				}
			})
		}
	}
}
