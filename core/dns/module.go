package dns

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// DnsModule is the top-level lifecycle manager for the DNS module.
// It coordinates the listener, router, upstream manager, cache, and statistics.
type DnsModule struct {
	config      *DnsModuleConfig
	listener    *DnsListener
	handler     *DnsHandler
	router      *Router
	upstreamMgr *UpstreamManager
	cache       *DnsCache // DNS 缓存模块（LRU + TTL 双淘汰）
	stats       DnsStats
	metrics     *DnsMetrics     // 指标收集器（新增）
	diagnostics *Diagnostics    // 诊断模块（新增）
	dispatcher  RouteDispatcher // xray-core 内部路由调度器（Start 前设置）
	mu          sync.RWMutex
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	healthy     bool
	// bootstrapExchange is the DNS exchange used for bootstrap resolution.
	// Nil uses the marked UDP client; tests replace it with a deterministic seam.
	bootstrapExchange func(addr, domain string) (*dns.Msg, error)
}

// NewDnsModule creates a new DnsModule with the given configuration.
func NewDnsModule(config *DnsModuleConfig) *DnsModule {
	if config == nil {
		config = DefaultDnsModuleConfig()
	}
	// Bind the egress interface before any dialer exists: every socket the
	// module opens, including one a caller creates before Start, must leave
	// through the physical interface once a TUN holds the default route.
	SetEgressInterface(config.EgressInterface)
	return &DnsModule{
		config: config,
		stats: DnsStats{
			RoutedQueries: make(map[string]int64),
			StartedAt:     time.Now(),
		},
		metrics:     NewDnsMetrics(),
		diagnostics: nil, // 在 Start 中创建，因为需要引用 module 自身
		// The default client is installed lazily in resolveBootstrap so tests
		// can substitute an exchange without constructing a module listener.
	}
}

// Start initializes and starts all DNS module components.
// It validates the configuration, creates the handler, router, upstream manager,
// and listener, and begins serving DNS queries on the configured address.
func (m *DnsModule) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.healthy {
		return fmt.Errorf("dns module: already started")
	}

	if err := m.config.Validate(); err != nil {
		return fmt.Errorf("dns module: invalid config: %w", err)
	}

	m.ctx, m.cancel = context.WithCancel(context.Background())

	// Initialize diagnostics (requires module reference).
	m.diagnostics = NewDiagnostics(m)

	// Initialize statistics.
	m.stats = DnsStats{
		RoutedQueries: make(map[string]int64),
		StartedAt:     time.Now(),
	}

	// Reset metrics (fresh start).
	m.metrics.Reset()

	// 解析 bootstrap domain — 当 DNS 上游地址是域名时，用系统 DNS 解析出 IP。
	// 避免 DNS 模块自身依赖 DNS 的循环依赖。
	resolvedBootstrap := map[string]string{}
	if len(m.config.Bootstrap) > 0 {
		log.Printf("[dns module] bootstrap: %d domains to resolve: %v", len(m.config.Bootstrap), m.config.Bootstrap)
		resolved := m.resolveBootstrap(m.config.Bootstrap)
		resolvedBootstrap = resolved
		log.Printf("[dns module] bootstrap: resolved %d/%d domains", len(resolved), len(m.config.Bootstrap))
		for domain, ip := range resolved {
			log.Printf("[dns module] bootstrap: %s → %s", domain, ip)
		}
		for i, upstream := range m.config.Upstreams {
			if upstream.Bootstrap {
				continue
			}
			before := upstream.Addr
			if upstream.Protocol == "https" {
				// the URL stays; the dialer substitutes the resolved IP
				if u, err := url.Parse(upstream.Addr); err == nil {
					m.config.Upstreams[i].ServerName = u.Hostname()
				}
				continue
			}
			// 从上游地址中提取主机名
			host, port, err := net.SplitHostPort(upstream.Addr)
			if err != nil {
				// 格式不符合 host:port，尝试直接匹配
				if ip, ok := resolved[upstream.Addr]; ok {
					m.config.Upstreams[i].Addr = ip + ":53"
					log.Printf("[dns module] bootstrap: upstream %s → %s (was %s)", upstream.ID, m.config.Upstreams[i].Addr, before)
				} else {
					log.Printf("[dns module] bootstrap: upstream %s addr=%s not resolved, keeping as-is", upstream.ID, upstream.Addr)
				}
				continue
			}
			if net.ParseIP(host) == nil {
				m.config.Upstreams[i].ServerName = host
				if ip, ok := resolved[host]; ok {
					m.config.Upstreams[i].Addr = net.JoinHostPort(ip, port)
					log.Printf("[dns module] bootstrap: upstream %s → %s (was %s)", upstream.ID, m.config.Upstreams[i].Addr, before)
				} else {
					log.Printf("[dns module] bootstrap: upstream %s host=%s not resolved, keeping as-is", upstream.ID, host)
				}
			}
		}
	} else {
		log.Printf("[dns module] bootstrap: no domains to resolve (list is empty)")
	}

	// 为所有缺失端口的上游地址补充默认端口
	for i, upstream := range m.config.Upstreams {
		if upstream.Protocol == "https" {
			continue
		}
		if _, _, err := net.SplitHostPort(upstream.Addr); err != nil {
			// 没有端口号，根据协议补充
			port := "53"
			switch upstream.Protocol {
			case "tcp-tls", "tls":
				port = "853"
			}
			m.config.Upstreams[i].Addr = net.JoinHostPort(upstream.Addr, port)
			log.Printf("[dns module] added default port %s to upstream %s (protocol=%s)", port, upstream.Addr, upstream.Protocol)
		}
	}

	// 打印最终上游列表
	log.Printf("[dns module] upstream list after bootstrap:")
	for _, u := range m.config.Upstreams {
		log.Printf("[dns module]   id=%s addr=%s protocol=%s proxy_tag=%s", u.ID, u.Addr, u.Protocol, u.ProxyTag)
	}

	// Create the UpstreamManager.
	m.upstreamMgr = NewUpstreamManager(m.config.Upstreams)
	m.upstreamMgr.SetBootstrapIPs(resolvedBootstrap)
	m.upstreamMgr.SetGroupTags(m.config.GroupTags)

	// Set xray-core internal dispatcher (if configured before Start).
	if m.dispatcher != nil {
		m.upstreamMgr.SetDispatcher(m.dispatcher)
	}

	// Set proxy address resolver from ProxyMap (if configured).
	if len(m.config.ProxyMap) > 0 {
		proxyMap := m.config.ProxyMap
		m.upstreamMgr.SetProxyAddrResolver(func(proxyTag string) string {
			if addr, ok := proxyMap[proxyTag]; ok {
				return addr
			}
			return ""
		})
	}

	// Initialize cache if enabled.
	if m.config.Cache.Enabled {
		m.cache = NewDnsCache(&m.config.Cache)
		log.Printf("[dns module] cache initialized: size=%d, minTTL=%d, maxTTL=%d, prefetch=%v",
			m.config.Cache.Size, m.config.Cache.MinTTL, m.config.Cache.MaxTTL, m.config.Cache.Prefetch)
	} else {
		m.cache = nil
		log.Printf("[dns module] cache disabled")
	}

	// Build rules from config.
	rules := make([]*DnsRule, len(m.config.Rules))
	for i, rc := range m.config.Rules {
		rules[i] = &DnsRule{
			ID:           rc.ID,
			Domain:       rc.Domain,
			DomainSuffix: rc.DomainSuffix,
			DomainRegex:  rc.DomainRegex,
			IP:           rc.IP,
			QueryType:    rc.QueryType,
			ClientIP:     rc.ClientIP,
			Upstream:     rc.Upstream,
			Action:       rc.Action,
			Policy:       rc.Policy,
		}
	}

	defaultUpstream := selectDefaultUpstream(m.config)

	// Create the Router.
	router, err := NewRouter(rules, m.config.Upstreams, defaultUpstream)
	if err != nil {
		m.cancel()
		return fmt.Errorf("dns module: failed to create router: %w", err)
	}
	m.router = router

	// Create the DNS handler with the configured timeout.
	timeout := time.Duration(m.config.Listener.Timeout) * time.Second
	m.handler = NewDnsHandler(timeout, m)

	// Create the DNS listener.
	m.listener = NewDnsListener(&m.config.Listener, m.handler)

	// Start the listener.
	log.Printf("[dns module] starting DNS listener on %s", m.config.Listener.ListenAddr)
	if err := m.listener.Start(); err != nil {
		m.cancel()
		return fmt.Errorf("dns module: failed to start listener: %w", err)
	}

	m.healthy = true
	log.Printf("[dns module] started successfully: %s", m.config.String())
	return nil
}

func selectDefaultUpstream(config *DnsModuleConfig) string {
	if config.DefaultUpstream != "" {
		return config.DefaultUpstream
	}
	defaultUpstream := ""
	for _, u := range config.Upstreams {
		if !u.Bootstrap {
			defaultUpstream = u.ID
			if defaultUpstream == "" {
				defaultUpstream = u.Addr
			}
			// Continue iterating — the LAST non-bootstrap upstream wins.
		}
	}
	if defaultUpstream == "" && len(config.Upstreams) > 0 {
		u := config.Upstreams[len(config.Upstreams)-1]
		defaultUpstream = u.ID
		if defaultUpstream == "" {
			defaultUpstream = u.Addr
		}
	}
	return defaultUpstream
}

// defaultBootstrapExchange queries one bootstrap server for an A record.
// newMarkedDnsClient sets SO_MARK=0x80 so the query bypasses iptables DNS
// redirect rules; the bootstrap client only overrides the timeout so a dead
// server fails fast and the next candidate is tried.
func defaultBootstrapExchange(addr, domain string) (*dns.Msg, error) {
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(domain), dns.TypeA)
	msg.RecursionDesired = true
	client := newMarkedDnsClient("udp")
	client.Timeout = 3 * time.Second
	client.Dialer.Timeout = 3 * time.Second
	resp, _, err := client.Exchange(msg, addr)
	return resp, err
}

// firstUsableA returns the first non-loopback, non-unspecified A record.
func firstUsableA(resp *dns.Msg) (string, bool) {
	if resp == nil || resp.Rcode != dns.RcodeSuccess {
		return "", false
	}
	for _, ans := range resp.Answer {
		a, ok := ans.(*dns.A)
		if !ok || a.A == nil {
			continue
		}
		if a.A.IsLoopback() || a.A.IsUnspecified() {
			continue
		}
		return a.A.String(), true
	}
	return "", false
}

// resolveBootstrap resolves a list of domain names using the system DNS.
// Returns a map of domain → first resolved IP address.
// Public fallback servers, when configured, are tried only after every system
// DNS attempt failed at the transport level. Any DNS response from a system
// server, including NXDOMAIN, NODATA, SERVFAIL, REFUSED or an unusable answer,
// is final for that domain and suppresses the fallback.
func (m *DnsModule) resolveBootstrap(domains []string) map[string]string {
	resolved := make(map[string]string, len(domains))
	if len(domains) == 0 {
		return resolved
	}

	// A system response is authoritative for the domain; the fallback group is
	// used only when no system server produced any response.
	sysServers, fallbackServers := m.collectBootstrapDns()
	if len(sysServers) == 0 && len(fallbackServers) == 0 {
		log.Printf("[dns module] warning: no DNS servers available for bootstrap resolution")
		return resolved
	}
	if len(sysServers) > 0 {
		log.Printf("[dns module] resolving %d bootstrap domains using %d system DNS servers", len(domains), len(sysServers))
		for _, s := range sysServers {
			log.Printf("[dns module]   bootstrap DNS: %s", s.String())
		}
	} else {
		log.Printf("[dns module] warning: no system DNS servers available for bootstrap resolution")
	}
	if len(fallbackServers) > 0 {
		log.Printf("[dns module] bootstrap: %d public fallback DNS servers configured", len(fallbackServers))
	}

	exchange := m.bootstrapExchange
	if exchange == nil {
		exchange = defaultBootstrapExchange
	}

	for _, domain := range domains {
		if domain == "" {
			continue
		}
		if net.ParseIP(domain) != nil {
			resolved[domain] = domain
			continue
		}

		gotSystemResponse := false
		for _, srv := range sysServers {
			addr := srv.String()
			resp, err := exchange(addr, domain)
			if err != nil || resp == nil {
				log.Printf("[dns module] bootstrap: %s via system DNS %s failed: %v", domain, addr, err)
				continue
			}
			// A valid DNS response ends resolution for this domain, whether or
			// not it carries a usable A record: public fallback must not be
			// queried after any answer from system DNS.
			gotSystemResponse = true
			if ip, ok := firstUsableA(resp); ok {
				resolved[domain] = ip
				log.Printf("[dns module] bootstrap resolved %s → %s via system DNS %s", domain, ip, addr)
			} else {
				log.Printf("[dns module] bootstrap: %s via system DNS %s returned rcode=%s answers=%d without a usable A record; public fallback suppressed",
					domain, addr, dns.RcodeToString[resp.Rcode], len(resp.Answer))
			}
			break
		}
		if _, ok := resolved[domain]; ok {
			continue
		}
		if gotSystemResponse {
			continue
		}
		if len(fallbackServers) == 0 {
			log.Printf("[dns module] warning: bootstrap resolution failed for %s (all system DNS exhausted, public fallback disabled)", domain)
			continue
		}

		log.Printf("[dns module] bootstrap: %s: no system DNS server returned a response; trying public fallback DNS", domain)
		for _, srv := range fallbackServers {
			addr := srv.String()
			resp, err := exchange(addr, domain)
			if err != nil || resp == nil {
				log.Printf("[dns module] bootstrap: %s via public fallback %s failed: %v", domain, addr, err)
				continue
			}
			if ip, ok := firstUsableA(resp); ok {
				resolved[domain] = ip
				log.Printf("[dns module] bootstrap resolved %s → %s via public fallback %s", domain, ip, addr)
			} else {
				log.Printf("[dns module] bootstrap: %s via public fallback %s returned rcode=%s answers=%d without a usable A record",
					domain, addr, dns.RcodeToString[resp.Rcode], len(resp.Answer))
			}
			break
		}
		if _, ok := resolved[domain]; !ok {
			log.Printf("[dns module] warning: bootstrap resolution failed for %s (system and public fallback exhausted)", domain)
		}
	}

	return resolved
}

// collectBootstrapDns collects the system bootstrap servers and the separately
// configured fallback group. It never appends any hardcoded public list.
func (m *DnsModule) collectBootstrapDns() (system []netip.AddrPort, fallback []netip.AddrPort) {
	seenSystem := make(map[string]bool)
	addSystem := func(list []string) {
		for _, s := range list {
			ap, err := netip.ParseAddrPort(s)
			if err != nil {
				continue
			}
			key := ap.String()
			if !seenSystem[key] {
				system = append(system, ap)
				seenSystem[key] = true
			}
		}
	}

	// 1. 配置中保存的系统 DNS（劫持发生前由 v2rayA 读取并写入配置）
	addSystem(m.config.BootstrapDns)

	// 2. /etc/resolv.conf 实时读取（劫持可能已生效，但过滤掉自身的地址避免自引用）
	for _, ap := range GetSystemDNS() {
		s := ap.String()
		if isOwnAddress(ap) {
			log.Printf("[dns module] bootstrap: skipping own address %s from system DNS", s)
			continue
		}
		if !seenSystem[s] {
			system = append(system, ap)
			seenSystem[s] = true
		}
	}

	// The fallback group is whatever the service configured; nothing is added
	// implicitly.
	seenFallback := make(map[string]bool)
	for _, s := range m.config.BootstrapFallbackDns {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			log.Printf("[dns module] bootstrap: ignoring invalid fallback DNS %q: %v", s, err)
			continue
		}
		if isOwnAddress(ap) {
			continue
		}
		key := ap.String()
		if !seenFallback[key] {
			fallback = append(fallback, ap)
			seenFallback[key] = true
		}
	}

	return system, fallback
}

// isOwnAddress 检查地址是否是 DNS 模块自身监听的地址。
// 用于过滤 bootstrap 中的自引用地址，避免循环。
func isOwnAddress(ap netip.AddrPort) bool {
	if !ap.Addr().IsLoopback() && !ap.Addr().IsPrivate() {
		return false
	}
	// 检查是否是常见的 DNS 模块自身地址
	selfAddrs := []string{
		"127.0.0.1:53",
		"127.2.0.17:53",
		"127.0.0.1:5353",
	}
	for _, addr := range selfAddrs {
		if parsed, err := netip.ParseAddrPort(addr); err == nil {
			if parsed == ap {
				return true
			}
		}
	}
	return false
}

// Stop gracefully shuts down the DNS module and all its components.
// It stops the listener and waits for all goroutines to complete.
func (m *DnsModule) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	SetEgressInterface("")

	if !m.healthy {
		return nil // Already stopped.
	}

	log.Printf("[dns module] stopping...")

	// Stop the listener.
	if m.listener != nil {
		if err := m.listener.Stop(); err != nil {
			log.Printf("[dns module] listener stop error: %v", err)
		}
	}

	if m.cancel != nil {
		m.cancel()
	}

	m.wg.Wait()
	m.healthy = false
	log.Printf("[dns module] stopped")
	return nil
}

// Healthy returns true if the DNS module is running and healthy.
func (m *DnsModule) Healthy() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if !m.healthy {
		return false
	}
	if m.listener == nil {
		return false
	}
	return m.listener.Healthy()
}

// Stats returns a map of current module statistics.
// This now includes rich metrics from the DnsMetrics collector.
func (m *DnsModule) Stats() map[string]interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Collect DnsStats (backward compatibility).
	m.stats.mu.Lock()
	totalQueries := m.stats.TotalQueries
	rejected := m.stats.RejectedQueries
	bypassed := m.stats.BypassedQueries
	cacheHits := m.stats.CacheHits
	cacheMisses := m.stats.CacheMisses
	avgRTT := m.stats.AvgRTT

	// Copy routed queries map.
	routedQueries := make(map[string]int64, len(m.stats.RoutedQueries))
	for k, v := range m.stats.RoutedQueries {
		routedQueries[k] = v
	}
	m.stats.mu.Unlock()

	// Collect cache stats if available.
	var cacheSize int
	var cacheHitRate float64
	var cacheEvictions int64
	var cachePrefetchCnt int64
	if m.cache != nil {
		cs := m.cache.Stats()
		cacheSize = cs.Size
		cacheHitRate = cs.HitRate
		cacheEvictions = cs.Evictions
		cachePrefetchCnt = cs.PrefetchCnt
	}

	// Build stats map (basic stats for backward compatibility).
	stats := map[string]interface{}{
		"healthy":          m.healthy,
		"listener":         m.config.Listener.String(),
		"total_queries":    totalQueries,
		"rejected_queries": rejected,
		"bypassed_queries": bypassed,
		"cache_hits":       cacheHits,
		"cache_misses":     cacheMisses,
		"cache_size":       cacheSize,
		"cache_hit_rate":   cacheHitRate,
		"cache_evictions":  cacheEvictions,
		"cache_prefetchs":  cachePrefetchCnt,
		"avg_rtt":          avgRTT.String(),
		"routed_queries":   routedQueries,
		"num_rules":        len(m.config.Rules),
		"num_upstreams":    len(m.config.Upstreams),
	}

	// Add rich metrics from DnsMetrics if available.
	if m.metrics != nil {
		snap := m.metrics.Snapshot()
		stats["metrics_total_queries"] = snap.TotalQueries
		stats["metrics_total_responses"] = snap.TotalResponses
		stats["metrics_total_errors"] = snap.TotalErrors
		stats["metrics_total_timeouts"] = snap.TotalTimeouts
		stats["metrics_cache_hits"] = snap.CacheHits
		stats["metrics_cache_misses"] = snap.CacheMisses
		stats["metrics_cache_evictions"] = snap.CacheEvictions
		stats["metrics_prefetch_count"] = snap.PrefetchCount
		stats["metrics_routed"] = snap.RoutedQueries
		stats["metrics_rejected"] = snap.RejectedQueries
		stats["metrics_bypassed"] = snap.BypassedQueries
		stats["metrics_uptime"] = snap.Uptime

		// Query type breakdown.
		if len(snap.QueriesByType) > 0 {
			stats["queries_by_type"] = snap.QueriesByType
		}

		// Rule hits.
		if len(snap.HitsByRule) > 0 {
			stats["rule_hits"] = snap.HitsByRule
		}

		// Latency buckets.
		if len(snap.LatencyBuckets) > 0 {
			latencyMap := make(map[string]int64)
			for _, lb := range snap.LatencyBuckets {
				latencyMap[lb.Label] = lb.Count
			}
			stats["latency_distribution"] = latencyMap
		}

		// Upstream stats.
		if len(snap.QueriesByUpstream) > 0 {
			upstreamStats := make(map[string]map[string]interface{})
			for upstream, um := range snap.QueriesByUpstream {
				upstreamStats[upstream] = map[string]interface{}{
					"queries":   um.Queries,
					"successes": um.Successes,
					"errors":    um.Errors,
					"avg_rtt":   um.AvgRTT.String(),
					"min_rtt":   um.MinRTT.String(),
					"max_rtt":   um.MaxRTT.String(),
				}
			}
			stats["upstream_stats"] = upstreamStats
		}
	}

	return stats
}

// SetDispatcher sets the xray-core routing dispatcher for internal routing.
// Must be called before Start().
func (m *DnsModule) SetDispatcher(d RouteDispatcher) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dispatcher = d
}

// Config returns the module configuration.
func (m *DnsModule) Config() *DnsModuleConfig {
	return m.config
}

// GetRouter returns the router instance.
func (m *DnsModule) GetRouter() *Router {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.router
}

// GetUpstreamManager returns the upstream manager instance.
func (m *DnsModule) GetUpstreamManager() *UpstreamManager {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.upstreamMgr
}

// GetCache returns the DNS cache instance.
func (m *DnsModule) GetCache() *DnsCache {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cache
}

// GetMetrics returns the metrics collector.
func (m *DnsModule) GetMetrics() *DnsMetrics {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.metrics
}

// GetDiagnostics returns the diagnostics collector.
func (m *DnsModule) GetDiagnostics() *Diagnostics {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.diagnostics
}
