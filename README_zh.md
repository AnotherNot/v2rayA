<div align="center">

<img src="gui/public/static/v2raya-icon.svg" width="96" alt="v2rayA">

# v2rayA

**基于自带 Xray 内核的 Web 客户端，在 Linux、Windows 与 macOS 上提供透明代理。**

[English](README.md) · 简体中文 · [Русский](README_ru.md)

[运行环境](#运行环境) • [安装](#安装) • [首次运行](#首次运行) • [透明代理](#透明代理) • [数据与升级](#数据与升级) • [支持](#支持) • [关于本分支](#关于本分支)

</div>

v2rayA 以服务形式运行，通过浏览器操作，可部署在本机、路由器或 NAS 上。它导入 VMess、VLESS、Shadowsocks、Trojan、Hysteria2、TUIC、[Juicity](https://github.com/juicity)、AnyTLS、WireGuard、SOCKS5 与 HTTP(S) 的订阅和分享链接。节点编成组后，由实测延迟最低的成员或固定的成员出站，分流由 RoutingA 规则决定。不支持 ShadowsocksR。

> **本仓库是 [v2rayA](https://github.com/v2rayA/v2rayA) 的一个分支。** 它保留上游的名称、结构与许可证，并带有自己的改动——见[关于本分支](#关于本分支)。Releases 从 [AnotherNot/v2rayA](https://github.com/AnotherNot/v2rayA) 发布；APT 与 DNF 软件源、AUR、Gentoo、brew、snap 及 OpenWrt 仍然提供上游原版。

## 运行环境

| 组件 | 要求 |
| --- | --- |
| 内核 | 与 `v2raya` **版本相同**的 `v2raya_core`，放在同一目录或 `PATH` 中。下列软件包和安装程序都同时安装两者；手动安装时两者版本必须一致 |
| 规则数据 | `/usr/share/v2raya` 或 `/usr/local/share/v2raya` 中的 `geoip.dat` 与 `geosite.dat`。软件包自带；手动安装时首次启动从 GitHub 下载，下载失败则退出 |
| Linux 透明代理 | root 权限；`redirect` 与 `tproxy` 需要 `iptables` 或 `nftables`；`tun` 需要 `/dev/net/tun` 与 iproute2 的 `ip` 命令 |
| Windows | Windows 10 build 14393 及以上；`tun` 需要管理员权限；未提权启动时运行在 lite 模式，仍可设置当前用户的系统代理 |
| macOS | `tun` 需要 root 权限；以普通用户启动时运行在 lite 模式，改为提供系统代理 |
| 浏览器 | 当前版本的 Chrome、Edge、Firefox 或 Safari |

## 安装

下列软件包同时安装 `v2raya`、`v2raya_core` 与服务定义。安装后按各平台给出的命令启用服务。APT 与 DNF 软件源、AUR、Gentoo、brew、snap 及 OpenWrt 提供的是上游原版，而非本分支；下文提到本仓库的渠道提供的才是本分支。

<details>
<summary><strong>Debian、Ubuntu 与其他 APT 发行版</strong></summary>

软件包由 [Dae Universe 软件源](https://github.com/daeuniverse/repo-for-linux)提供。

```sh
sudo apt update
sudo apt install curl
```

APT 3.0 及以上：

```sh
sudo curl -fsSL -o /etc/apt/sources.list.d/daeuniverse.sources https://daeuniverse.pages.dev/daeuniverse.sources
```

APT 3.0 以下：

```sh
sudo curl -fsSL -o /etc/apt/sources.list.d/daeuniverse.list https://daeuniverse.pages.dev/daeuniverse.list
```

然后导入密钥并安装：

```sh
sudo curl -fsSL -o /usr/share/keyrings/daeuniverse-archive-goose.gpg https://daeuniverse.pages.dev/daeuniverse-archive-goose.gpg
sudo apt update
sudo apt install v2raya
sudo systemctl enable --now v2raya
```

修改服务单元请用 `sudo systemctl edit --full v2raya.service`；直接修改已安装的文件会在下次升级时被覆盖。

发布页也提供 `installer_debian_x64_<version>.deb`（或 `arm64`），供无法使用该软件源的机器安装：

```sh
sudo dpkg -i installer_debian_x64_<version>.deb
```

</details>

<details>
<summary><strong>Fedora、RHEL、openSUSE 与其他 RPM 发行版</strong></summary>

Fedora、RHEL 及其衍生版：

```sh
sudo curl -fsSL -o /etc/yum.repos.d/daeuniverse.repo https://daeuniverse.pages.dev/daeuniverse.repo
sudo dnf install v2raya
```

openSUSE：

```sh
sudo curl -fsSL -o /etc/zypp/repos.d/daeuniverse.repo https://daeuniverse.pages.dev/daeuniverse.repo
sudo zypper install v2raya
```

然后启用服务：

```sh
sudo systemctl enable --now v2raya
```

发布页也提供 `installer_redhat_x64_<version>.rpm`（或 `arm64`）：

```sh
sudo rpm -i installer_redhat_x64_<version>.rpm
sudo systemctl enable --now v2raya
```

</details>

<details>
<summary><strong>Arch Linux</strong></summary>

AUR 中的 `v2raya` 从源码构建，`v2raya-bin` 使用发布的二进制文件。发布页也提供 `installer_archlinux_<arch>_<version>.pkg.tar.zst`，可用 `pacman -U` 安装。

```sh
paru -S v2raya-bin
sudo systemctl enable --now v2raya
```

</details>

<details>
<summary><strong>Gentoo、Alpine 与其他 OpenRC 系统</strong></summary>

在 Gentoo 上，从 [gentoo-zh](https://github.com/gentoo-zh/overlay) overlay 安装，再启用服务：

```sh
sudo emerge net-proxy/v2rayA
sudo rc-update add v2raya default
sudo rc-service v2raya start
```

在 Alpine 上，从[发布页](https://github.com/AnotherNot/v2rayA/releases)取 `installer_alpine_x64_${VERSION}.apk`（或 `arm64`）。包内包含 OpenRC 脚本与 `/etc/conf.d/v2raya`；该包未用 Alpine 信任库中的密钥签名，因此需要 `--allow-untrusted`：

```sh
sudo apk add --allow-untrusted ./installer_alpine_x64_${VERSION}.apk
sudo rc-update add v2raya default
sudo rc-service v2raya start
```

其他系统从[发布页](https://github.com/AnotherNot/v2rayA/releases)下载 `v2raya_linux_x64_${VERSION}.tar.gz`（或 `arm64`），并使用 [`install/universal/`](install/universal/) 中的 OpenRC 文件。以下命令在仓库检出目录中执行，`VERSION` 为不带前缀 `v` 的版本号，示例为 x64：

```sh
mkdir -p /tmp/v2raya
tar -xzf "v2raya_linux_x64_${VERSION}.tar.gz" -C /tmp/v2raya
sudo install -m755 /tmp/v2raya/v2raya /usr/bin/v2raya
sudo install -m755 /tmp/v2raya/v2raya_core /usr/bin/v2raya_core
sudo install -m755 install/universal/v2raya.initd /etc/init.d/v2raya
sudo install -m644 install/universal/v2raya.confd /etc/conf.d/v2raya
sudo rc-update add v2raya default
sudo rc-service v2raya start
```

</details>

<details>
<summary><strong>Docker</strong></summary>

该分支发布 GitHub Container Registry 镜像，覆盖 `linux/amd64` 与 `linux/arm64`。`latest` 随每个非预发布版本更新；每个发布同时带有版本标签（`2.5.14` 与 `v2.5.14`）。无需登录：

```sh
docker run -d --restart=always --network=host \
  --cap-drop ALL --cap-add NET_ADMIN --cap-add NET_RAW \
  --device /dev/net/tun --security-opt no-new-privileges \
  --name v2raya \
  -e V2RAYA_LOG_FILE=/tmp/v2raya.log \
  -v /lib/modules:/lib/modules:ro \
  -v /etc/resolv.conf:/etc/resolv.conf \
  -v /etc/v2raya:/etc/v2raya \
  ghcr.io/anothernot/v2raya:latest
```

以下示例针对 Linux 宿主机，只赋予透明代理所需的宿主机网络、两个 capability 与 TUN 设备；不需要 `--privileged`。若希望根文件系统只读，可加 `--read-only --tmpfs /tmp --tmpfs /run -e V2RAYA_V2RAY_ASSETSDIR=/etc/v2raya`；geo 数据库会在首次启动时下载到数据卷。若要用源码构建镜像（只需要 Docker）：

```sh
docker build -f install/docker/Dockerfile -t v2raya-local .
docker run -d --restart=always --network=host \
  --cap-drop ALL --cap-add NET_ADMIN --cap-add NET_RAW \
  --device /dev/net/tun --security-opt no-new-privileges \
  --name v2raya \
  -e V2RAYA_LOG_FILE=/tmp/v2raya.log \
  -v /lib/modules:/lib/modules:ro \
  -v /etc/resolv.conf:/etc/resolv.conf \
  -v /etc/v2raya:/etc/v2raya \
  v2raya-local
```

改用桥接网络时，需要映射 2017 端口和使用的入站端口，在设置中开启端口共享，并设置端口共享的用户名和密码；缺少任一项时，入站只监听容器的回环地址，映射的端口会拒绝连接。这种方式不提供透明代理。

[`install/docker/docker-compose.yaml`](install/docker/docker-compose.yaml) 以 Compose 配置文件（profile）的形式提供两种方案，并说明首次启动和端口共享：

```sh
docker compose -f install/docker/docker-compose.yaml --profile transparent up -d  # 宿主机网络
docker compose -f install/docker/docker-compose.yaml --profile socks up -d        # 桥接网络，映射 SOCKS5
```

</details>

<details>
<summary><strong>Windows</strong></summary>

[发布页](https://github.com/AnotherNot/v2rayA/releases)的 `installer_windows_inno_x64_<version>.exe`（或 `arm64`）安装两个二进制文件并注册服务。同一发布页也提供 `v2raya_windows_x64_<version>.zip`（或 `arm64`），供不使用安装程序的机器。winget 包与 scoop bucket 尚未发布；请使用安装程序或压缩包。

</details>

<details>
<summary><strong>macOS</strong></summary>

[tap](https://github.com/v2rayA/homebrew-v2raya) 安装两个二进制文件。以 root 启动的服务提供 `tun` 透明代理，以当前用户启动的服务运行在 lite 模式，只提供系统代理：

```sh
brew tap v2raya/v2raya
brew install v2raya/v2raya/v2raya
sudo brew services start v2raya   # root：tun
brew services start v2raya        # 当前用户：系统代理
```

用 `sudo` 启动的服务要用 `sudo brew services stop v2raya` 停止；Homebrew 会提示，以 root 启动过的 formula 在升级或卸载时需要 `sudo rm` 它列出的路径。

</details>

<details>
<summary><strong>OpenWrt</strong></summary>

[v2raya-openwrt](https://github.com/v2rayA/v2raya-openwrt) 软件源与官方 packages 源目前打包的是 2.2.7.x，搭配独立的 `xray-core`，不是本文描述的版本。在它们更新之前，按下一节的方式手动安装 `arm64` 或 `x64` 的发布二进制文件，并自行编写 init 脚本。

</details>

<details>
<summary><strong>其他 Linux，不使用软件包</strong></summary>

从[发布页](https://github.com/AnotherNot/v2rayA/releases)下载 `v2raya_linux_x64_<version>.tar.gz`（或 `arm64`）与 `SHA256SUMS`，校验并解压归档，把两个二进制文件安装到 `/usr/bin`：

```sh
grep " v2raya_linux_x64_${VERSION}.tar.gz\$" SHA256SUMS | sha256sum -c -
tar -xzf "v2raya_linux_x64_${VERSION}.tar.gz"
sudo install -m755 v2raya v2raya_core /usr/bin/
```

使用 systemd 时：

```sh
sudo install -m644 install/universal/v2raya.service /etc/systemd/system/v2raya.service
sudo systemctl daemon-reload
sudo systemctl enable --now v2raya
```

使用 OpenRC 时，参照上一节的文件。另有单独维护的 [snap](https://snapcraft.io/v2raya)。

</details>

## 首次运行

服务默认监听 `127.0.0.1:2017`；如需从其他机器访问，请传入 `--address 0.0.0.0:2017`，并用防火墙或 TLS 反向代理限制访问。第一个注册的账户就是管理员；注册表单会要求填写首次启动时打印的一次性安装令牌（该令牌也会写入配置目录的 `setup-token` 文件），创建账户后令牌会被删除。因此在共享网络中先限制访问再注册。

打开界面并创建管理员。随后的引导流程依次导入订阅或分享链接、把节点加入组、选择路由规则；内核由仪表板的启动按钮或页面顶部的状态按钮启动。

内核运行后，把应用指向带规则的 SOCKS5 `127.0.0.1:20170`（默认唯一开启的入站；其余在设置 → 地址与端口中），或者在仪表板开启透明代理并从下表选择模式。组内有多个已连接成员时，使用实测延迟最低的成员，类型为 Random 时分散连接；固定某个成员后，该组只经它出站。订阅可在订阅页手动更新，也可按设置中的间隔自动更新。

日常操作——节点、分组、模式、DNS、日志、备份——在 [docs/user-guide.md](docs/user-guide.md) 中有逐步说明（俄文版：[docs/user-guide-ru.md](docs/user-guide-ru.md)）。

<img src="docs/images/screenshot.png" alt="仪表板，明暗两种主题" width="100%">

## 透明代理

| 平台 | 模式 |
| --- | --- |
| Linux | `redirect`、`tproxy`、`tun`；`--lite` 下为 GNOME 与 KDE 的系统代理 |
| macOS | `tun`；`--lite` 下为系统代理 |
| Windows | `tun`、系统代理 |

系统代理模式修改桌面的代理设置，只覆盖遵守该设置的应用；其他模式拦截流量。

`tun` 模式下，内核打开 TUN 设备并配置地址；自动路由（默认开启）时由 v2rayA 安装路由和 DNS 设置，否则由用户自己的脚本完成。内核自己的连接、direct 出站与 DNS 模块的上游查询不会进入 TUN（Linux 通过套接字标记，Windows 与 macOS 通过绑定物理网卡）。到达 TUN 的 53 端口明文 DNS 由内核的 DNS 模块回答，加密 DNS 不被拦截。v2rayA 与内核始终被排除，其他进程可在设置里按可执行文件名排除。更精确的直连路由与静态路由不经过 TUN。

已知限制：Windows 与 macOS 上直接向局域网 DNS 查询的应用仍会绕过 TUN。系统解析器不受影响：Windows 指向 TUN 网关，macOS 指向内核在 `127.0.0.1` 上的监听，后者要求 53 端口空闲。

## 路由规则

<img src="docs/images/routinga.png" alt="RoutingA 编辑器，明暗两种主题" width="100%">

RoutingA 支持列表和文本两种编辑模式。列表模式为每条规则提供表单；文本模式提供行号、着色和逐行检查。编辑器旁有语法参考，规则可导入导出为文本文件。

地理数据库中的分类也可以不手写标签：编辑器里的分类选择器会列出本机上的 `geosite.dat`、`LoyalsoldierSite.dat` 和 `geoip.dat`，可按分类名搜索，对域名文件还可按域名搜索；点击分类可预览条目，并把生成的 `geosite:`、`geoip:` 或 `ext:` 表达式插入规则。**设置 → 地理资源** 中也可打开该选择器。

<img src="docs/images/geo-picker.png" alt="带搜索结果的分类选择器，明暗两种主题" width="100%">

## 数据与升级

SQLite 数据库 `v2raya.db` 与生成的内核配置位于配置目录：Linux 与 macOS 为 `/etc/v2raya`，Windows 服务为 `%ProgramData%\SYSTEM\v2rayA`，`--lite` 为用户配置目录，也可用 `--config` 指定。systemd 与 OpenRC 单元把日志写到 `/var/log/v2raya/v2raya.log`，也可用 `--log-file` 或 `V2RAYA_LOG_FILE` 指定。程序在更新订阅、下载规则数据、测量延迟、解析 DNS、启动时和每周一次向 GitHub 检查新版本，以及 VMess 节点失败时向 `pool.ntp.org` 查询时间（用于区分时钟错误与节点故障）时发起网络请求。

升级前先停止服务并备份配置目录。从 2.4 以下版本升级时，首次启动会迁移 BoltDB 数据库，旧文件保留为 `bolt.db.bak`（该名称已存在时为 `bolt.db.bak.1` 及后续编号），账户需要重新注册。`v2raya` 与 `v2raya_core` 必须一起升级：仪表板显示内核版本，版本不一致时显示横幅提示。

## 支持

问题请到 [Discussions](https://github.com/AnotherNot/v2rayA/discussions) 提问，缺陷请到 [Issues](https://github.com/AnotherNot/v2rayA/issues) 报告。

不要将本项目用于不合法用途。

## 关于本分支

这是 [v2rayA](https://github.com/v2rayA/v2rayA) 的一个受维护的分支——在原版中发现的缺陷应提交到那里，而不是这里。项目本身的作者见下文。

本分支的所有改动都由编码智能体编写。站在它背后的人决定添加什么、去掉什么、结果应该是什么样，在运行中的安装上逐项验证，并为结果负责。这些改动所依据的工作规则写在 [AGENTS.md](AGENTS.md) 里。没有被实际看到可用之前，一项改动就不算完成。

改动本身：路由模式按其作用命名，而不是绑定于某一个地区，存储在它们背后的值也已迁移到新名称；默认 DNS 解析器不绑定地区；blocklist 规则集的更新器从原先绑定的那一个集合泛化而来；随项目提供的规则预设在真实节点上验证过；分组增加了随机这一负载均衡类型；默认只启用一个带规则的 SOCKS5 入站；测得的节点速度会被保存，而不是每次打开页面都重新测量；项目可在容器中用一条命令构建；本分支发布自己的 releases。

凡有现成形状可循之处，都没有另起炉灶。[docs/README.md](docs/README.md#what-the-code-stands-on) 完整列出了代码所依托的东西；简而言之：分享链接方言与规则索引格式来自 [v2rayN](https://github.com/2dust/v2rayN)，路由模型与均衡器标签来自 [Xray-core](https://github.com/XTLS/Xray-core)——`v2raya_core` 本身即其分支，DNS 协议层处理来自 [miekg/dns](https://github.com/miekg/dns)，公开的俄罗斯规则集来自 [runetfreedom](https://github.com/runetfreedom/russia-v2ray-rules-dat)，geo 文件来自 [v2fly/domain-list-community](https://github.com/v2fly/domain-list-community) 与 [v2fly/geoip](https://github.com/v2fly/geoip)，规则语法来自 [RoutingA](https://github.com/v2rayA/RoutingA)。

凡此处的某行代码、某种结构或某个机制重复了第三方方案，该方案及其许可证均属其作者，本仓库不主张任何功劳。本分支的贡献是上述改动本身，以及让它们持续通过构建与测试的工作。

## 致谢

由 [@mzz2017](https://github.com/mzz2017) 创立。Material Design 3 界面、内核内建的 TUN 与 2.5 的服务端重构由 [@Zakkaus](https://github.com/Zakkaus) 完成。OpenRC 文件来自 [Gentoo 中文社区](https://gentoozh.org)。路由数据来自 [v2fly/domain-list-community](https://github.com/v2fly/domain-list-community) 与 [v2fly/geoip](https://github.com/v2fly/geoip)，blocklist 模式使用 [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat)。透明代理规则参考了 [zfl9/ss-tproxy](https://github.com/zfl9/ss-tproxy) 与 [hq450/fancyss](https://github.com/hq450/fancyss)。

## 许可证

[AGPL-3.0-only](LICENSE)。内核是 [Xray-core](https://github.com/XTLS/Xray-core) 的分支，采用 MPL-2.0。
