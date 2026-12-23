# Routing rules

RoutingA is the rule language of v2rayA. **Settings → RoutingA** opens the editor; the rules apply to the rule inbounds (SOCKS5/HTTP with rules) when their mode is RoutingA and to the transparent proxy when its policy is _Same as the rule port_. A custom inbound bound to RoutingA has its own rule text, see below.

## Syntax

One rule per line: conditions, joined with `&&`, then `->` and an outbound. Rules match from top to bottom and the first match wins, while entries inside one condition are OR-ed: `domain(full: a.com, domain: b.org)` matches either host. `default:` names the outbound for everything unmatched; v2rayA always places it last as the catch-all, wherever the line appears in the text. Without a `default:` line, unmatched traffic goes to the first proxy group (normally `proxy`). A line starting with `#` is a comment. v2rayA puts a few rules of its own in front: the proxy servers' addresses and Apple's push service go direct, and an `inboundTag(...)` condition replaces the rule's usual inbound scope.

```
default: proxy
domain(geosite:category-ads-all) -> block
domain(geosite:cn) -> direct
ip(geoip:private, geoip:cn) -> direct
```

Domain matching compares the hostname: `domain:` matches the domain and its subdomains, `full:` matches one exact host, `contains:` and a bare value match a literal substring anywhere in the hostname, and `regexp:` uses Go's RE2 syntax with a partial (unanchored) match — anchor it as `(^|\.)example\.com$` to match a domain and its subdomains; `.*\.example\.net` does not match the apex `example.net`.

| Condition         | Matches                                                                                                                                                                  |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `domain(...)`     | `domain:` the domain and its subdomains, `full:` the exact host, `contains:` or a bare value a literal substring, `regexp:` a Go RE2 pattern, `geosite:<category>`, `ext:"file.dat:tag"`; several entries are OR |
| `ip(...)`         | an address, a CIDR (quote IPv6: `ip("2001:db8::/32")`), `geoip:<code>`, `ext:"file.dat:tag"`                                                                             |
| `port(...)`       | destination ports and ranges, `port(80, 443, 1000-2000)`                                                                                                                 |
| `sourcePort(...)` | source ports                                                                                                                                                             |
| `network(...)`    | `tcp`, `udp`                                                                                                                                                             |
| `protocol(...)`   | sniffed protocol: `http`, `tls`, `quic`, `bittorrent` (needs **Sniffing** on)                                                                                            |
| `source(...)`     | source addresses and CIDRs                                                                                                                                               |
| `inboundTag(...)` | the inbound the connection arrived on                                                                                                                                    |

## Outbounds

`proxy`, `direct` and `block` are built in. Every other proxy group is an outbound under its own name once it has a connected member; the rules fail to apply otherwise. Group names are case-sensitive and shown exactly as stored; the RoutingA form lists every group, but a group with no connected servers or a legacy name that does not follow the name rule cannot be selected, and saving rules that reference such a group or a missing outbound is refused. A group referenced by `default:` or a rule cannot be deleted. A SOCKS or HTTP server outside v2rayA is declared once and used like a group (an `ext:` file goes into the rule-data directory):

```
outbound: office = socks(address: 192.168.1.10, port: 1080)
outbound: gateway = http(address: 10.0.0.1, port: 8080, user: 'name', pass: 'secret')
domain(domain: corp.example) -> office
```

## Categories

`geosite:` categories come from the v2fly [domain-list-community](https://github.com/v2fly/domain-list-community) and `geoip:` codes from [v2fly/geoip](https://github.com/v2fly/geoip); v2rayA downloads whichever file is missing on first start, a package may ship its own build. Frequently used: `geosite:cn`, `geosite:geolocation-!cn`, `geosite:category-ai-!cn`, `geosite:private`, `geosite:category-ads-all`, `geosite:greatfire`, `geosite:netflix`, `geosite:youtube`, `geosite:telegram`, `geosite:openai`; `geoip:cn`, `geoip:private` and the country codes. The `!` in names such as `geosite:geolocation-!cn` and `geosite:category-ai-!cn` is part of the category name, not negation. An attribute narrows a category: `geosite:apple@cn`, `geosite:category-games@cn`.

Names that exist only in Loyalsoldier's builds (`gfw`, `apple-cn`, `google-cn`, `geoip:telegram`) are not in these files; the core refuses them with `illegal domain rule` or `illegal ip rule`. **Update blocklist data** downloads that build (from `v2rayA/dist-v2ray-rules-dat`) as `LoyalsoldierSite.dat`, and rules can then use it as `domain(ext:"LoyalsoldierSite.dat:gfw")`.

Check a tag against the files on this machine before borrowing it from someone else's list: `geosite:category-ru` and `geoip:ru` exist in the standard builds, but bare `geosite:ru`, `geosite:ru-blocked` and `geoip:ru-blocked` do not — they live only in custom geo builds, as do single-service names like `geosite:gosuslugi` (covered by `geosite:category-gov-ru`). Saving rules with an unknown tag is refused with the tag named, and so is importing a set that carries one.

## Category picker

The editor includes a category picker that browses the geo files on this machine and writes the `geosite:`, `geoip:` or `ext:` expressions for you. Clicking a category previews it and marks it for insertion, and its checkbox marks or unmarks it; marked categories appear as removable chips with a count, and **Clear** empties the selection. Selections survive paging, searches and file switches, keep the order they were marked in, and each marked category keeps its own attributes. In the form mode, the button on a `domain(...)` condition lists site categories (`geosite.dat`, `LoyalsoldierSite.dat`) and appends the chosen expressions, comma-separated, to that condition's arguments; on an `ip(...)` condition it lists IP categories (`geoip.dat`) and does the same. In the text mode, the **Geo categories** button in the header opens the same picker with Site/IP tabs and inserts the comma-separated expressions at the cursor.

The file selector offers a fixed set of files: `geosite.dat` and `LoyalsoldierSite.dat` for domains, and `geoip.dat` for IP addresses. Categories from `LoyalsoldierSite.dat` are inserted as `ext:"LoyalsoldierSite.dat:gfw"` (with attributes, `ext:"LoyalsoldierSite.dat:apple@cn"`), because those names are not in `geosite.dat`.

Category names can be searched, and site files can also be searched by domain text (at least two characters; results are grouped by domain and name the categories that contain it, and clicking a category previews it). Categories, entries and domain results are loaded page by page with **Load more**. The preview shows an entry's type where the file records one (substring, domain, full domain or regex) and the attributes present on a category. Clicking one or more attributes narrows the preview to entries that carry all of them (AND): `geosite:google@cn` requires `cn`, and `geosite:google@cn@ads` requires both. Attribute keys are lower-case and separated with `@`. A `!` in a geosite name such as `geolocation-!cn` or `category-ai-!cn` is a literal part of the category name; in a `geoip:` code a leading `!` is the core's reverse-match prefix and is not part of the name. Attributes belong to the category being previewed: switching categories starts a fresh filter, and changing attributes updates only that category's marked expression without affecting other marked categories.

The picker only reads the files in the asset directory; it does not download or replace them. A running core keeps the copy it loaded at startup, so after changing a file, restart the core (saving rules reloads a running core) before expecting the rules and the core to agree. A missing or unreadable file is shown with its error and its search stays disabled. **Update blocklist data** remains the download path for `LoyalsoldierSite.dat`.

**Settings → Geo assets** lists all three files with whether each is available, missing or unreadable, its size, modification time, category and entry counts, and the local and remote versions where the service reports them. From there you can refresh the list, update or delete `LoyalsoldierSite.dat` (the same blocklist update as the settings row, including a custom link), and open this category picker to copy an expression. `geosite.dat` and `geoip.dat` have no update action in the service: they are downloaded on startup when missing or installed with the package.

Current limits: only `geosite.dat`, `LoyalsoldierSite.dat` and `geoip.dat` are offered in the picker (other files must be written as `ext:` rules by hand); the picker does not look up which CIDR contains an address; and saving rules validates file and tag names, not attribute keys, so a hand-typed attribute the file does not carry saves but matches no entry.

## The editor

The list mode edits each rule with a form; the text mode shows line numbers, colouring and a check per line. The reference beside the editor inserts examples at the cursor, and its **Templates** section holds complete rule sets for the common policies: insert one above your own rules, or replace the whole rule set with it. Rules are imported and exported as a text file.

The Russia template sends `geosite:category-ru` directly, except for its listed proxy-first domains; everything else uses the proxy. It is a bundled snapshot of [routinga-russia](https://github.com/wywywywycloud/routinga-russia), not a live-updating list, and requires a `geosite.dat` containing `category-ru`.

Russian IP addresses (`geoip:ru`) and private hostnames and IP addresses (`geosite:private`, `geoip:private`) also go directly; the proxy exceptions take precedence.

The Iran template sends private hostnames and IP addresses (`geosite:private`, `geoip:private`), Iranian domains (`geosite:category-ir`) and Iranian IP addresses (`geoip:ir`) directly; everything else uses the proxy. It requires a `geosite.dat` containing `category-ir`.

Saving reloads a running core with the new rules; when the core rejects them, v2rayA puts the previous rules back and shows the core's error, which names the offending text. A stopped core takes the rules on its next start.

## Rule sources

Rules can be imported from a URL instead of written by hand: the **Rule source** panel above the editor. It shows the address, the version the source last served and — when the index names several sets — a picker for which set to import. An import replaces the rules, so the editor reloads and shows what the source brought. Importing the same version twice answers that nothing changed, and forgetting the source keeps the rules, so an applied set is never left empty.

A source is an index document in the v2rayN routing-template shape: a `version` and `routingItems`, each with `remarks`, an optional `domainStrategy`, and either an inline `ruleSet` string (a JSON array of `{outboundTag, domain, ip, port, network, protocol}` entries) or a `url` pointing at one. Only `port`, `network`, `domain`, `ip`, `protocol` and `outboundTag` survive the conversion — a `process` condition or a missing `outboundTag` rejects the set. A set whose geo tags are absent from the files on this machine is refused with the tags named, before anything is stored. The `docs/examples/rule-sources/routing-template.json` file in the repository is a minimal hostable example: publish it anywhere over HTTP(S) and paste the link into the panel.

## Custom inbounds

A custom inbound bound to RoutingA has its own rule text that applies to that inbound only. It takes rules, not definitions: `default:` and `outbound:` lines are ignored, and traffic no rule matches goes to the group chosen in the form. End the text with a catch-all such as `network(tcp, udp) -> direct` to route everything else yourself.
