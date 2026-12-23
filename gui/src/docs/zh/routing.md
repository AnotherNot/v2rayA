# 分流规则

RoutingA 是 v2rayA 的规则语言。**设置 → RoutingA** 打开编辑器；规则作用于带规则的入站（SOCKS5/HTTP 带规则），当其模式为 RoutingA 时，和策略为“与规则端口相同”的透明代理。绑定到 RoutingA 的自定义入站有自己的规则文本，见下文。

## 语法

每行一条规则：若干条件以 `&&` 连接，再接 `->` 和出口。规则自上而下匹配，首条匹配的规则生效；同一个条件内的多个条目是“或”的关系，例如 `domain(full: a.com, domain: b.org)` 匹配其中任一主机。`default:` 指定未匹配流量的出口；无论这行写在文本的什么位置，v2rayA 都把它放在最后作为兜底。未写 `default:` 时，未匹配的流量走第一个代理分组（通常是 `proxy`）。以 `#` 开头的行是注释。v2rayA 会在前面加几条自己的规则：代理服务器的地址与 Apple 推送服务直连；带 `inboundTag(...)` 条件的规则不再限于原来的入站范围。

```
default: proxy
domain(geosite:category-ads-all) -> block
domain(geosite:cn) -> direct
ip(geoip:private, geoip:cn) -> direct
```

域名匹配对象是主机名：`domain:` 匹配该域名及其子域名，`full:` 只匹配一个确切主机，`contains:` 和不带前缀的值按字面子串匹配（主机名任意位置包含即可），`regexp:` 使用 Go 的 RE2 语法且是部分匹配（不自动锚定）——要匹配一个域名及其子域名，请写成 `(^|\.)example\.com$` 这样的锚定形式；`.*\.example\.net` 匹配不到裸域名 `example.net`。

| 条件              | 匹配对象                                                                                                                            |
| ----------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| `domain(...)`     | `domain:` 域名及其子域名，`full:` 确切主机名，`contains:` 或不带前缀的值按字面子串匹配，`regexp:` Go RE2 正则，`geosite:<类别>`，`ext:"文件.dat:标签"`；同一条件内的多个条目为“或” |
| `ip(...)`         | 地址、CIDR（IPv6 要加引号：`ip("2001:db8::/32")`）、`geoip:<代码>`、`ext:"文件.dat:标签"`                                           |
| `port(...)`       | 目标端口与范围，如 `port(80, 443, 1000-2000)`                                                                                       |
| `sourcePort(...)` | 源端口                                                                                                                              |
| `network(...)`    | `tcp`、`udp`                                                                                                                        |
| `protocol(...)`   | 探测到的协议：`http`、`tls`、`quic`、`bittorrent`（需要开启**嗅探**）                                                               |
| `source(...)`     | 源地址与 CIDR                                                                                                                       |
| `inboundTag(...)` | 连接进入的入站                                                                                                                      |

## 出口

`proxy`、`direct`、`block` 内置。其他代理分组在有已连接成员后即可按名称作为出口，否则规则无法应用。分组名称区分大小写，并按原样显示；RoutingA 表单会列出所有分组，但没有已连接服务器的分组或不符合命名规则的旧分组无法选择，引用这些分组或不存在的出口的规则也会被拒绝保存。被 `default:` 或规则引用的分组无法删除。v2rayA 之外的 SOCKS 或 HTTP 服务器声明一次后像分组一样使用（`ext:` 的文件放在规则数据目录）：

```
outbound: office = socks(address: 192.168.1.10, port: 1080)
outbound: gateway = http(address: 10.0.0.1, port: 8080, user: 'name', pass: 'secret')
domain(domain: corp.example) -> office
```

## 类别

`geosite:` 类别来自 v2fly 的 [domain-list-community](https://github.com/v2fly/domain-list-community)，`geoip:` 代码来自 [v2fly/geoip](https://github.com/v2fly/geoip)；v2rayA 首次启动时下载缺少的文件，软件包也可能自带它们的构建。常用的有 `geosite:cn`、`geosite:geolocation-!cn`、`geosite:category-ai-!cn`、`geosite:private`、`geosite:category-ads-all`、`geosite:greatfire`、`geosite:netflix`、`geosite:youtube`、`geosite:telegram`、`geosite:openai`；`geoip:cn`、`geoip:private` 与各国家代码。`geosite:geolocation-!cn`、`geosite:category-ai-!cn` 等名称中的 `!` 是类别名的一部分，不表示取反。属性可缩小类别范围：`geosite:apple@cn`、`geosite:category-games@cn`。

只存在于 Loyalsoldier 构建中的名称（`gfw`、`apple-cn`、`google-cn`、`geoip:telegram`）不在这两个文件里，内核会以 `illegal domain rule` 或 `illegal ip rule` 拒绝。**更新 blocklist 数据**会把该构建（来自 `v2rayA/dist-v2ray-rules-dat`）下载为 `LoyalsoldierSite.dat`，之后规则可以写成 `domain(ext:"LoyalsoldierSite.dat:gfw")`。

## 分类选择器

编辑器提供分类选择器，用于浏览本机的地理文件并生成 `geosite:`、`geoip:` 或 `ext:` 表达式。点击分类会预览并将其标记为待插入，复选框可标记或取消标记；已标记分类以可移除的标签和数量显示，**清除** 可清空选择。选择在分页、搜索和切换文件后保留，按标记顺序插入，每个分类各自保留属性：切换分类会重置筛选，修改属性只更新该分类的已标记表达式。列表模式下，`domain(...)` 条件上的按钮列出站点分类（`geosite.dat`、`LoyalsoldierSite.dat`），并将所选表达式以逗号分隔追加到该条件的参数中；`ip(...)` 条件上的按钮列出 IP 分类（`geoip.dat`），行为相同。文本模式下，标题栏的 **地理分类** 按钮以相同的选择器打开站点/IP 标签页，并把逗号分隔的表达式插入光标位置。

文件下拉只提供固定的几个文件：域名使用 `geosite.dat` 和 `LoyalsoldierSite.dat`，IP 地址使用 `geoip.dat`。来自 `LoyalsoldierSite.dat` 的分类会写成 `ext:"LoyalsoldierSite.dat:gfw"`（带属性时如 `ext:"LoyalsoldierSite.dat:apple@cn"`），因为这些名称不在 `geosite.dat` 中。

可以搜索分类名称，站点文件还可以按域名文本搜索（至少 2 个字符；结果按域名分组并列出包含它的分类，点击分类即可预览）。分类、条目和域名结果都通过 **加载更多** 分页加载。预览显示条目的类型（文件记录的类型：子串、域名、完整域名或正则）以及分类上存在的属性。点击一个或多个属性会把预览缩小到同时具备这些属性的条目（AND）：`geosite:google@cn` 要求 `cn`，`geosite:google@cn@ads` 要求两者。属性键为小写，用 `@` 分隔。`geolocation-!cn`、`category-ai-!cn` 等 geosite 名称中的 `!` 是分类名的一部分；`geoip:` 代码开头的 `!` 是核心的反向匹配前缀，不属于名称。

选择器只读取资源目录中的文件，不会下载或替换它们。正在运行的核心会保留启动时加载的副本，因此替换文件后需要重启核心（保存规则会重新加载运行中的核心），规则与核心才会一致。文件缺失或无法读取时会显示对应错误，其搜索保持禁用。**更新 blocklist 数据** 仍是下载 `LoyalsoldierSite.dat` 的途径。

**设置 → 地理资源** 会列出这三个文件，显示各自可用、缺失或无法读取的状态、大小、修改时间、分类和条目数量，以及服务提供的本地和远程版本。你可以在这里刷新列表、更新或删除 `LoyalsoldierSite.dat`（与设置项中的 blocklist 更新相同，包括自定义链接），并打开本分类选择器复制表达式。服务没有为 `geosite.dat` 和 `geoip.dat` 提供更新操作：它们在启动时缺失会被下载，或随软件包安装。

当前限制：选择器只提供 `geosite.dat`、`LoyalsoldierSite.dat` 和 `geoip.dat`（其他文件需手写 `ext:` 规则）；不提供按地址查找所属 CIDR 的功能；保存规则只校验文件名和标签名，不校验属性键，因此手写的、文件中不存在的属性可以保存但匹配不到任何条目。

## 编辑器

列表模式用表单编辑每条规则；文本模式提供行号、着色和逐行检查。编辑器旁的语法参考可把示例插入到光标处，其中**模板**一节是常见策略的完整规则集：插入到自己的规则之前，或者用它替换整个规则集。规则可导入导出为文本文件。

俄罗斯模板让 `geosite:category-ru` 直连，但排在它前面的例外域名走代理；其余流量也走代理。此模板是 [routinga-russia](https://github.com/wywywywycloud/routinga-russia) 的内置快照，不会自动更新，并且需要包含 `category-ru` 的 `geosite.dat`。

俄罗斯 IP 地址（`geoip:ru`）以及局域网域名和 IP 地址（`geosite:private`、`geoip:private`）也直连；代理例外规则优先。

伊朗模板让局域网域名和 IP 地址（`geosite:private`、`geoip:private`）、伊朗域名（`geosite:category-ir`）以及伊朗 IP 地址（`geoip:ir`）直连；其余流量走代理。此模板需要包含 `category-ir` 的 `geosite.dat`。

保存后运行中的内核以新规则重新加载；内核拒绝规则时 v2rayA 恢复原规则并显示内核的错误，错误信息指出出错的内容。已停止的内核在下次启动时读取新规则。

## 自定义入站

绑定到 RoutingA 的自定义入站有自己的规则文本，只作用于该入站。它只接受规则，不接受定义：`default:` 与 `outbound:` 行被忽略，未命中任何规则的流量走表单里选择的分组。要自己决定其余流量的去向，在末尾加一条兜底规则，如 `network(tcp, udp) -> direct`。
