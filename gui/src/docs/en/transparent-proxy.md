# Transparent proxy

With the transparent proxy on, traffic reaches the core without any application setting; what is covered depends on the implementation. **Settings → Transparent Proxy/System Proxy** turns it on and picks the splitting policy; the setting below it picks the implementation.

## Policies

| Policy                | Traffic through the proxy                                                                                                                                                                           |
| --------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Do not split          | everything                                                                                                                                                                                          |
| Proxy except allowlist | everything except the allowlist domains and addresses (`geosite:cn`, `geoip:cn`) and private addresses; sites outside the allowlist, Google and Hong Kong and Macao addresses are proxied even when an allowlist rule would match |
| Proxy only blocklist  | the domains in the blocklist set (`gfw` and `greatfire` from Loyalsoldier's file) and Telegram's address ranges; run **Update blocklist data** first, the mode is refused without the file          |
| Same as the rule port | the rule port's mode, including RoutingA                                                                                                                                                            |

## Implementations

| Implementation | Platforms                                                    | Notes                                                                                                        |
| -------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------ |
| `redirect`     | Linux                                                        | iptables/nftables `REDIRECT`; TCP only, plus DNS on port 53 redirected to the core's DNS module (port 52353) in the *service and interception* mode             |
| `tproxy`       | Linux                                                        | iptables/nftables `TPROXY`; TCP and UDP                                                                      |
| `tun`          | Linux, Windows, macOS                                        | the core opens a TUN device; TCP and UDP; excludes v2rayA and the core by itself                             |
| System proxy   | Windows; Linux and macOS when not running as root (`--lite`) | sets the desktop's proxy settings (GNOME and KDE on Linux); only applications that honour them are covered   |

`redirect` and `tproxy` need root and `iptables` or `nftables`; `tun` needs `/dev/net/tun` and `ip` on Linux and administrator rights on Windows and macOS.

**Excluded Interface Prefixes** keeps traffic arriving on the named interfaces (Docker bridges, VPN tunnels; `docker*`, `veth*`, `wg*`, `ppp*` by default) out of `redirect` and `tproxy`; their DNS is still intercepted in the *service and interception* mode.

`--redirect-respect-bound-device` (Linux) lets TCP sockets bound to a device with `SO_BINDTODEVICE` bypass `redirect`: NetworkManager's connectivity checks are such sockets, and a redirected check reports a limited connection and keeps applications offline. Off by default. When it is on, the service marks those sockets with `0x80` through cgroup BPF; that needs kernel 5.14 or later and cgroup v2, and `redirect` fails to start when they are missing.

## TUN

The core creates the TUN device and assigns its address. With **Auto Route** on, v2rayA installs the routes and, in the *service and interception* mode, points the system resolver at the core; with it off, the setup and teardown scripts under **Configure Route Script** do.

What never enters the TUN: the core's own connections, the `direct` outbound and the DNS module's upstream queries (by socket mark on Linux, by binding to the physical interface on Windows and macOS). v2rayA and the core are always excluded; **TUN Excluded Processes** excludes more by executable name, one per line, for connections whose owning process can be identified; in the *service and interception* mode their DNS still goes to the core's DNS module. Routes more specific than the default (connected networks, static routes) bypass the TUN as well.

In the *service and interception* mode, plain DNS on port 53 that reaches the TUN is answered by the core's DNS module according to the DNS rules; encrypted DNS is not intercepted. On Windows the system resolver is pointed at the TUN gateway, on macOS at the core's listener on `127.0.0.1`, which needs port 53 free.

In the other two modes the TUN builds no such relay and neither platform's system resolver is changed; a query that still arrives is routed directly out of the device. With **Auto Route** off and the route script in charge, the same holds: v2rayA installs no resolver setting, so the script owns DNS as well.

Known limitation: on Windows and macOS an application that queries a LAN resolver directly still bypasses the TUN.

## DNS

**Settings → DNS Settings** holds the mode and the rules the core's DNS module follows.

| Mode                    | DNS module | System queries                                                                                  |
| ----------------------- | ---------- | ----------------------------------------------------------------------------------------------- |
| Off                     | not running | untouched                                                                                          |
| Service only            | running    | untouched: the resolvers, the firewall DNS rules and the TUN relay are left alone               |
| Service and interception | running    | redirected to it: the resolver is repointed and port 53 is diverted                              |

The mode decides two separate things — whether the module runs, and whether the system's queries are sent to it — which the *service only* mode answers differently. `Off` and *service only* both let plain TCP/UDP 53 pass through `redirect`, `tproxy` and the system proxy, and send it straight out of `tun`; there is no need to leave interception for encrypted DNS, which is never sent to the module. Choose *service only* when another program already points DNS at v2rayA, and `Off` when nothing should answer DNS for you at all.

**Settings → DNS Settings** holds the rules the core's DNS module follows: which upstream answers which domains, and whether the query goes out directly. The defaults send private names to `127.0.0.1:53` (`localhost`, which needs a resolver listening there) and everything else to `1.0.0.1` through the proxy. An outbound of `direct` queries directly; a single outbound name (such as `proxy`) is forced on the query, bypassing the routing rules; a group name sends the query through the local SOCKS inbound, where the routing rules — balancers included — pick the member. The rule with an empty domain list answers every domain no other rule names. An upstream is an address (`8.8.8.8`, `dns.google`), `tcp://host`, `tls://host` for DNS over TLS or `https://host/dns-query` for DNS over HTTPS; DNS over QUIC is not supported and is refused on save. The **Geo categories** button on a rule opens the category picker and appends a `geosite:<tag>` entry from `geosite.dat` on a new line; manual typing stays available. Only bare `geosite:` tags from `geosite.dat` are accepted here, because the DNS module does not expand `ext:` files or `@` attributes.

The rules can be imported from a URL instead of written by hand: the **Rule source** panel in the same dialog. It shows the address and the version last served. The source publishes rules in this project's own shape (an upstream and an outbound per rule) — not the DNS template other clients exchange, which carries no per-domain mapping and no outbound assignment, and not a v2rayN routing template either. There is no maintained public DNS set to point at; the two default rules are the whole starting point most installs need. A hostable DNS document is `{version, remarks, rules}`, where each rule carries `upstream`, `domain` (empty means fallback), `outbound` and `action` (`route`, `reject` or `bypass`); a bare rule array works too, versioned by its content hash. The `docs/examples/rule-sources/dns-rules.json` file in the repository is such a document. Importing the same version twice answers that nothing changed, and forgetting the source keeps the rules.

`Off` hides the rules and keeps them: nothing would read them, and dropping them would make switching the mode back on a different configuration.

Saving writes the rules and the mode as two requests, and the dialog reports which of them the service accepted. A refusal after the rules were stored is named as such, so the retry sends only what is still missing.

### DNS fallback mode

**Settings → DNS Settings → DNS Fallback Mode** controls whether the DNS module may use public DNS when the system resolver is unusable. The setting is stored independently of the DNS mode and also governs bootstrapping and direct resolver behavior, so it stays visible even when the DNS module is off.

- **System DNS, then public DNS** (default): system DNS is tried first. Public DNS is queried only when every system DNS attempt fails at transport level — a timeout, a dial error or a connection refused. Any DNS response stops resolution and never queries public DNS, including NXDOMAIN, NODATA or an empty answer, SERVFAIL/REFUSED, and unusable loopback or unspecified answers. The public fallback list uses Alibaba (`223.5.5.5`, `223.6.6.6`), Tencent (`119.29.29.29`), Google (`8.8.8.8`, `8.8.4.4`), Cloudflare (`1.1.1.1`, `1.0.0.1`), Quad9 (`9.9.9.9`) and OpenDNS (`208.67.222.222`), plus their IPv6 equivalents.
- **System DNS only**: only system DNS and the direct upstreams you configure are used; public DNS is never contacted.

Risks and trade-offs:

- With **System DNS, then public DNS**, if system DNS is broken or unreachable, hostnames being bootstrapped or queried are sent to third-party public DNS providers and are visible to them. Valid DNS responses — NXDOMAIN, NODATA, SERVFAIL, REFUSED and empty or unusable answers — do not trigger public queries.
- With **System DNS only**, no third-party public DNS is ever contacted, but when system DNS is unavailable or blocked, or returns unusable or negative answers, bootstrapping upstream hostnames can fail and DNS module startup or upstream resolution can degrade.

The default is **System DNS, then public DNS** for compatibility with earlier releases; change it in **Settings → DNS Settings**. Changing the fallback mode does not change DNS rules. The default DNS rules send private names to `localhost` and everything else to `1.0.0.1` through the proxy — that is a separate, visible, editable rule that sends non-private queries to Cloudflare through the proxy. Edit or replace the rules to use different DNS servers; the fallback mode does not affect them.

When `/etc/resolv.conf` is missing, v2rayA does not create it or write a hardcoded public nameserver (`223.6.6.6`) into it. In interception mode v2rayA writes only its own listener and, where applicable, the saved, system or configured resolver fallback; system DNS remains the source of bootstrap servers.

Practical guidance: choose **System DNS only** when no third-party DNS queries are allowed and system DNS works or you have configured direct DNS upstreams; choose **System DNS, then public DNS** when system DNS may be broken or blocked and upstream hostname bootstrap is needed.

## Sharing with the LAN

**Port Sharing** makes the SOCKS, HTTP and custom inbounds listen on all interfaces instead of `127.0.0.1`, so other devices can use this machine as their proxy; the API port stays on loopback. To route their traffic through the transparent proxy as well, use `redirect`, `tproxy` or `tun`, turn on **IP Forward**, keep the interface they arrive on out of the excluded prefixes, and point their default gateway at this machine; the system proxy modes cannot do this.

**IP Forward** (Settings → Proxy) writes `net.ipv4.ip_forward = 1` into the Linux kernel (and IPv6 forwarding alongside it; macOS and BSD use `net.inet.ip.forwarding`). Without forwarding the kernel drops packets addressed to other hosts, so a gateway cannot hand transit traffic to the transparent proxy at all. It affects only traffic forwarded for other devices, not this machine's own connections, and v2rayA writes the value again on every start and when the setting is saved, so it does not depend on it surviving a reboot.

Example for a Linux router with the LAN on `eth0` and the uplink on `eth1`: turn on **Port Sharing** and set its username and password if LAN devices use a proxy port; keep `eth0` out of **Excluded Interface Prefixes** (the defaults are `docker*`, `veth*`, `wg*`, `ppp*`); choose `tproxy` (TCP and UDP) or `redirect` (TCP only) as the transparent implementation; turn on **IP Forward**; and set the LAN devices' default gateway to this machine. Their plain DNS on port 53 is answered by the core's DNS module in the service-and-interception mode; otherwise configure their DNS to a resolver on this machine. Do this only on a network you control: every forwarded packet is routed by the policy you chose.
