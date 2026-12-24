# Inbounds and sharing

An inbound is a port on which the core accepts connections from applications or other devices.

## Built-in inbounds

**Settings → Address and Ports** sets them; 0 closes a proxy inbound and lets the API port be chosen at random.

| Inbound           | Default | Routing                                                            |
| ----------------- | ------- | ------------------------------------------------------------------ |
| SOCKS5            | off     | everything through `proxy`                                         |
| HTTP              | off     | everything through `proxy`                                         |
| SOCKS5 with rules | `20170` | the rule port's mode                                               |
| HTTP with rules   | off     | the rule port's mode                                               |
| VMess with rules  | off     | a VMess inbound for other devices; the page shows its share link   |
| API               | random  | the core's own gRPC API on `127.0.0.1`; v2rayA uses it for logs, statistics and latency |

The proxy inbounds listen on `127.0.0.1`. **Port Sharing** (Settings → Proxy) makes them listen on all interfaces so phones and other machines on the LAN can use them, but only after a port-sharing username and password are set; without both the ports stay on loopback. The API port always stays on loopback. On a network you do not trust, add a custom inbound with a username and password for the other devices and close the built-in SOCKS and HTTP ports, or block them in the firewall.

The **API** port is the core's own gRPC API, not v2rayA's web interface on port 2017. v2rayA enables only the services it needs: `LoggerService` (Logs), `StatsService` (dashboard traffic) and `ObservatoryService` (group latency probes). `HandlerService` — the core's external control API for adding or removing handlers and outbounds — is deliberately not exposed: the loopback port has no authentication, and anything that could reach it would be able to rewrite routing.

## Custom inbounds

**Settings → Custom Inbound Ports** adds SOCKS or HTTP inbounds with their own port, an optional username and password, and their own routing: either a fixed proxy group, or RoutingA rules written for that inbound, with the chosen group as the fallback (`default:` is ignored there). Two custom inbounds can therefore send traffic to two different groups, and an inbound whose rules end in `network(tcp, udp) -> direct` bypasses the proxy for every application pointed at it.

The tag is the inbound's name in the core configuration and in `inboundTag(...)` conditions.

### Example: an authenticated SOCKS port for the LAN

| Field | Value |
| --- | --- |
| Tag | `lan-socks` |
| Protocol | SOCKS |
| Port | `10808` |
| Proxy group | `proxy` |
| Binding mode | Direct selection |
| Username / Password | `lan` / `change-me` |

Where this port listens depends on two things: **Port Sharing** (Settings → Proxy) must be on, and the custom inbound itself must carry both a username and a password. With both it listens on `0.0.0.0:10808` and asks for its own credentials; with either missing it stays on `127.0.0.1:10808`. Port Sharing's username and password protect the built-in SOCKS and HTTP inbounds; this port uses the credentials on its own form. The group must have at least one connected member.

### Example: one inbound with its own rules

| Field | Value |
| --- | --- |
| Tag | `work-rules` |
| Protocol | HTTP |
| Port | `10809` |
| Proxy group | `work` |
| Binding mode | RoutingA rules |
| Username / Password | empty |

```
domain(geosite:category-ads-all) -> block
domain(domain: corp.example) -> proxy
network(tcp, udp) -> direct
```

These rules apply only to `work-rules`; an explicit `inboundTag(...)` inside a rule replaces that scope. `default:` and `outbound:` lines are ignored: traffic that no rule matches falls to the group chosen in the form (`work`), and the final `network(tcp, udp) -> direct` wins over that fallback for everything not matched earlier — remove it to send the rest to `work`. Without credentials the port stays on loopback even with Port Sharing on, which suits an application on the same machine. If `work` has no connected member, the fallback rule is skipped.

## Docker and port mapping

In a container started with `--network=host` the inbounds and the transparent proxy act on the host. With bridge networking, publish port 2017 and the inbound ports you use, turn on Port Sharing and set its username and password so they listen on the container's interfaces; the transparent proxy then only sees the container. v2rayA cannot tell whether a mapped port is free on the host.
