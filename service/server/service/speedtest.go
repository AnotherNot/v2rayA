package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/common/httpClient"
	"github.com/v2rayA/v2rayA/common/netguard"
	"github.com/v2rayA/v2rayA/common/redact"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/serverObj"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
	"github.com/v2rayA/v2rayA/pkg/util/log"
)

// Draft throughput probe: one download per node through a temporary core,
// reported back and dropped. It mirrors TestHttpLatency's setup (a no-op
// merge of the two is future work) but measures bytes per second instead of
// time to first byte, and never persists the result.
const (
	// HttpSpeedTestURL is the default probe endpoint; the bytes query is set
	// from the requested maxBytes.
	HttpSpeedTestURL = "https://speed.cloudflare.com/__down"
	// HttpSpeedMaxBytes caps one probe; the default URL is asked for 10 MiB.
	HttpSpeedMaxBytes = 10 << 20
	// HttpSpeedFallbackBytes is the smaller request retried once when the
	// default Cloudflare endpoint answers HTTP 429 (observed through WARP).
	HttpSpeedFallbackBytes = 2 << 20
)

// validateSpeedTestURL checks a user-supplied probe URL; an empty testURL
// validates the default endpoint instead.
func validateSpeedTestURL(testURL string) error {
	checkURL := testURL
	if checkURL == "" {
		checkURL = HttpSpeedTestURL
	}
	u, err := url.Parse(checkURL)
	if testURL != "" && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "") {
		return common.Coded("INVALID_TEST_URL", fmt.Errorf("test URL %q must be an HTTP or HTTPS URL with a host", testURL), map[string]interface{}{"testUrl": testURL})
	}
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := netguard.CheckURL(ctx, u); err != nil {
		return common.Coded("INVALID_TEST_URL", fmt.Errorf("test URL host is not a public address: %w", err), map[string]interface{}{"testUrl": u.Hostname()})
	}
	return nil
}

// TestHttpSpeed downloads testURL (at most maxBytes) through each node and
// reports the throughput in which.Speed ("12.4 Mbit/s" or an error token). An
// empty testURL takes the default Cloudflare endpoint, sized from maxBytes;
// non-positive maxBytes takes the default cap.
func TestHttpSpeed(which []*configure.Which, timeout time.Duration, maxParallel int, testURL string, maxBytes int64) ([]*configure.Which, error) {
	if err := validateSpeedTestURL(testURL); err != nil {
		return nil, err
	}
	var whiches = configure.NewWhiches(which)
	which = whiches.Get()
	for i := len(which) - 1; i >= 0; i-- {
		if which[i].TYPE == configure.SubscriptionType {
			which = append(which[:i], which[i+1:]...)
		}
	}
	if len(which) == 0 {
		return which, nil
	}
	v2rayRunning := v2ray.ProcessManager.Running()
	wg := new(sync.WaitGroup)
	vms := make([]serverObj.ServerObj, len(which))
	loc := configure.NewLocator()
	for i := range which {
		which[i].Speed = ""
		sr, err := loc.Locate(&which[i].NodeRef)
		if err != nil {
			which[i].Speed = err.Error()
			continue
		}
		vms[i] = sr.ServerObj
	}
	var (
		tmpl *v2ray.Template
		err  error
	)
	if v2rayRunning {
		tmpl, err = v2ray.NewTemplateFromConnectedServers(nil)
		if err != nil {
			if !errors.Is(err, v2ray.NoConnectedServerErr) {
				log.Warn("NewTemplateFromConnectedServers: %v", err)
			}
		}
	}
	if tmpl == nil {
		tmpl = v2ray.NewEmptyTemplate(&configure.Setting{
			RulePortMode: configure.AllowlistMode,
			TcpFastOpen:  configure.Default,
			MuxOn:        configure.No,
			Transparent:  configure.TransparentClose,
		})
		tmpl.SetAPI(nil)
	}
	handedOver := false
	defer func() {
		if !handedOver {
			_ = tmpl.Close()
		}
	}()
	inboundPortMap := make([]string, len(vms))
	pluginPortMap := make(map[int]int)
	// The probe inbounds exist for one measurement and have no credentials;
	// they never leave loopback, even when port sharing serves the LAN.
	listenAddr := "127.0.0.1"
	var toClose []io.Closer
	defer func() {
		for _, l := range toClose {
			_ = l.Close()
		}
	}()
	for i, v := range vms {
		if which[i].Speed != "" {
			continue
		}
		t := time.Now()
		var port int
		for {
			l, err := net.Listen("tcp", listenAddr+":0")
			if err == nil {
				port = l.Addr().(*net.TCPAddr).Port
				toClose = append(toClose, l)
				l2, err2 := net.ListenPacket("udp", listenAddr+":"+strconv.Itoa(port))
				if err2 == nil {
					toClose = append(toClose, l2)
					break
				}
			}
			if time.Since(t) > 3*time.Second {
				return nil, fmt.Errorf("could not find a free local port for the speed test within 3 s")
			}
		}
		v2rayInboundPort := strconv.Itoa(port)
		pluginPort := 0
		if v.NeedPluginPort() {
			for {
				l, err := net.Listen("tcp", "127.0.0.1:0")
				if err == nil {
					toClose = append(toClose, l)
					port = l.Addr().(*net.TCPAddr).Port
					l2, err2 := net.ListenPacket("udp", "127.0.0.1:"+strconv.Itoa(port))
					if err2 == nil {
						toClose = append(toClose, l2)
						break
					}
				}
				if time.Since(t) > 3*time.Second {
					return nil, fmt.Errorf("could not find a free local port for the speed test within 3 s")
				}
			}
			pluginPort = port
			pluginPortMap[i] = port
		}
		err := tmpl.InsertMappingOutbound(v, v2rayInboundPort, false, pluginPort, "socks")
		if err != nil {
			if strings.Contains(err.Error(), "unsupported") {
				which[i].Speed = "UNSUPPORTED PROTOCOL"
				continue
			}
			return nil, err
		}
		tmpl.Inbounds[len(tmpl.Inbounds)-1].Listen = listenAddr
		inboundPortMap[i] = v2rayInboundPort
	}
	for _, l := range toClose {
		_ = l.Close()
	}
	toClose = nil
	time.Sleep(30 * time.Millisecond)
	tmpl.Routing.DomainStrategy = "AsIs"
	addHosts(tmpl, vms)
	tmpl.SetOutboundSockopt()
	v2ray.ProcessManager.SetLatencyTesting(true)
	handedOver = true
	if err := v2ray.ProcessManager.Start(tmpl); err != nil {
		v2ray.ProcessManager.SetLatencyTesting(false)
		if v2rayRunning && configure.GetConnectedServers() != nil {
			if restoreErr := v2ray.UpdateV2RayConfig(); restoreErr != nil {
				return nil, fmt.Errorf("%v; cannot restart v2ray-core: %w", err, restoreErr)
			}
		}
		return nil, err
	}
	wg = new(sync.WaitGroup)
	cc := make(chan interface{}, maxParallel)
	for i := range which {
		if which[i].Speed != "" {
			log.Warn("Error[%v]%v: %v", i+1, which[i].Speed, redact.Link(which[i].Link))
			continue
		}
		wg.Add(1)
		go func(i int) {
			cc <- nil
			defer func() { <-cc; wg.Done() }()
			httpSpeed(which[i], inboundPortMap[i], timeout, testURL, maxBytes)
			log.Info("Speed done[%v]%v: %v", i+1, which[i].Speed, redact.Link(which[i].Link))
		}(i)
	}
	wg.Wait()
	v2ray.ProcessManager.SetLatencyTesting(false)
	if v2rayRunning && configure.GetConnectedServers() != nil {
		if err := v2ray.UpdateV2RayConfig(); err != nil {
			return which, fmt.Errorf("cannot restart v2ray-core: %w", err)
		}
	} else {
		v2ray.ProcessManager.Stop(true)
	}
	if err := configure.NewWhiches(which).SaveSpeeds(); err != nil {
		return nil, fmt.Errorf("failed to save the speed test result: %v", err)
	}
	return which, nil
}

func httpSpeed(which *configure.Which, port string, timeout time.Duration, testURL string, maxBytes int64) {
	c, err := httpClient.GetHttpClientWithProxy("socks5://127.0.0.1:" + port)
	if err != nil {
		which.Speed = "SYSTEM ERROR"
		return
	}
	defer c.CloseIdleConnections()
	c.Timeout = timeout
	which.Speed, _ = speedProbe(c, testURL, maxBytes)
}

// speedRequestURL builds the probe URL. A user-supplied testURL is used as
// given; the built-in endpoint gets its bytes query set to size.
func speedRequestURL(testURL string, size int64) string {
	if testURL != "" {
		return testURL
	}
	u, err := url.Parse(HttpSpeedTestURL)
	if err != nil {
		return HttpSpeedTestURL
	}
	q := u.Query()
	q.Set("bytes", strconv.FormatInt(size, 10))
	u.RawQuery = q.Encode()
	return u.String()
}

// speedProbe measures one download and returns the formatted result plus the
// body bytes counted for the successful attempt. An empty testURL selects the
// built-in Cloudflare endpoint, whose bytes query follows maxBytes and which
// is retried once at HttpSpeedFallbackBytes on HTTP 429. A custom testURL is
// requested exactly as given and never retried.
func speedProbe(client *http.Client, testURL string, maxBytes int64) (speed string, bytes int64) {
	if maxBytes <= 0 {
		maxBytes = HttpSpeedMaxBytes
	}
	mbit, n, token, status := speedAttempt(client, speedRequestURL(testURL, maxBytes), maxBytes)
	if token == "" {
		return fmt.Sprintf("%.1f Mbit/s", mbit), n
	}
	if testURL == "" && status == http.StatusTooManyRequests && maxBytes > HttpSpeedFallbackBytes {
		mbit, n, token, _ = speedAttempt(client, speedRequestURL("", HttpSpeedFallbackBytes), HttpSpeedFallbackBytes)
		if token == "" {
			return fmt.Sprintf("%.1f Mbit/s", mbit), n
		}
	}
	return token, n
}

// speedAttempt performs one GET and, on a 2xx/3xx status, reads at most
// maxBytes and computes Mbit/s over the time spent on this attempt.
func speedAttempt(client *http.Client, reqURL string, maxBytes int64) (mbit float64, n int64, token string, status int) {
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return 0, 0, "SYSTEM ERROR", 0
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Connection", "close")
	req.Header.Set("User-Agent", "curl/7.70.0")
	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, speedErrorToken(err), 0
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		if retryAfter := resp.Header.Get("Retry-After"); retryAfter != "" {
			log.Warn("Speed test %s: HTTP %d, Retry-After: %s", redact.URL(reqURL), resp.StatusCode, retryAfter)
		} else {
			log.Warn("Speed test %s: HTTP %d", redact.URL(reqURL), resp.StatusCode)
		}
		return 0, 0, fmt.Sprintf("HTTP %d", resp.StatusCode), resp.StatusCode
	}
	n, err = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return 0, 0, speedErrorToken(err), resp.StatusCode
	}
	secs := time.Since(started).Seconds()
	if secs <= 0 {
		return 0, 0, "NOT STABLE", resp.StatusCode
	}
	return float64(n) * 8 / secs / 1e6, n, "", resp.StatusCode
}

func speedErrorToken(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "TIMEOUT"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "NOT STABLE"
	}
	return "PROXY ERROR"
}
