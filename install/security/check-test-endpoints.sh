#!/usr/bin/env bash
#
# Refuse tracked test/fixture content that names real proxy hosts, real IPs or
# credentials, and refuse credential material anywhere in the tracked tree.
# Only reserved names/addresses are accepted outright; reviewed pre-existing
# placeholders live in install/security/test-endpoint-baseline.txt as exact
# path + line-content hashes, so a new real endpoint is refused anywhere.
#
# Usage:
#   check-test-endpoints.sh                 scan the tree after a self-test
#   check-test-endpoints.sh --self-test     run the clean/bad fixture self-test
#   check-test-endpoints.sh --print-baseline  print the baseline for the tree
set -euo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo_root=$(git -C "$script_dir" rev-parse --show-toplevel)
mode=${1:-scan}

python3 - "$repo_root" "$mode" <<'PY'
import hashlib
import ipaddress
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

repo = Path(sys.argv[1]).resolve()
mode = sys.argv[2] if len(sys.argv) > 2 else "scan"
if mode not in {"scan", "--self-test", "--print-baseline"}:
    raise SystemExit(f"unknown mode {mode!r}")

SCRIPT_PATH = "install/security/check-test-endpoints.sh"
BASELINE_PATH = "install/security/test-endpoint-baseline.txt"

TEST_SCOPE = re.compile(
    r"(?:^|/)(?:testdata|__fixtures__|fixtures|test-fixtures|e2e)(?:/|$)"
    r"|_test\.go$"
    r"|\.(?:spec|test)\.ts$"
)

ALLOWED_NETWORKS = [
    ipaddress.ip_network(n)
    for n in (
        "0.0.0.0/8",
        "10.0.0.0/8",
        "100.64.0.0/10",
        "127.0.0.0/8",
        "169.254.0.0/16",
        "172.16.0.0/12",
        "192.0.0.0/24",
        "192.0.2.0/24",
        "192.88.99.0/24",
        "192.168.0.0/16",
        "198.18.0.0/15",
        "198.51.100.0/24",
        "203.0.113.0/24",
        "224.0.0.0/4",
        "240.0.0.0/4",
        "255.255.255.255/32",
        "::/128",
        "::1/128",
        "fc00::/7",
        "fe80::/10",
        "ff00::/8",
        "2001:db8::/32",
        "64:ff9b::/96",
    )
]

RESERVED_HOST_SUFFIXES = (".test", ".invalid", ".example", ".localhost", ".local")
RESERVED_EXACT_HOSTS = ("example.com", "example.net", "example.org")

# Credentials in test URLs must be obvious placeholders; anything else is
# refused or needs a reviewed baseline entry.
PLACEHOLDER_CREDENTIALS = {
    "",
    "admin",
    "p",
    "pass",
    "passw0rd",
    "password",
    "pw",
    "secret",
    "test",
    "test-password",
    "u",
    "user",
    "uuid",
    "v2raya",
}
ENCODED_USERINFO_SCHEMES = {"ss", "ssr", "vmess"}

CREDENTIAL_PATTERNS = [
    (re.compile(r"-----BEGIN (?:RSA |EC |DSA |OPENSSH |PGP )?PRIVATE KEY-----"), "private key header"),
    (re.compile(r"\bgh[pousr]_[A-Za-z0-9]{20,}\b"), "GitHub token"),
    (re.compile(r"\bgithub_pat_[A-Za-z0-9_]{20,}\b"), "GitHub token"),
    (re.compile(r"\bAKIA[0-9A-Z]{16}\b"), "AWS access key"),
    (re.compile(r"\bAIza[0-9A-Za-z_-]{35}\b"), "Google API key"),
    (re.compile(r"\bxox[baprs]-[A-Za-z0-9-]{10,}\b"), "Slack token"),
    (re.compile(r"\bsk-(?:live_|test_)?[A-Za-z0-9]{20,}\b"), "API secret"),
    (re.compile(r"\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b"), "JWT"),
]

URL_RE = re.compile(r"(?P<scheme>[A-Za-z][A-Za-z0-9+.-]*?)://(?P<rest>[^\s\"'`<>)\],;]+)")
HOST_FIELD_RE = re.compile(
    r"""(?:\b(?:Server|Host|Address|Addr|UpstreamAddr|Upstream|serverName|server|host|address|addr|upstream|sni)\b|"(?:server|host|address|addr|add|sni|serverName)")\s*[:=]\s*["'](?P<val>[^"']+)["']"""
)
IPV4_RE = re.compile(r"(?<![\w.])(\d{1,3}(?:\.\d{1,3}){3})(?![\w.])")


def allowed_ip(ip):
    if ip.version == 6 and ip.ipv4_mapped is not None:
        return allowed_ip(ip.ipv4_mapped)
    return any(ip in net for net in ALLOWED_NETWORKS if net.version == ip.version)


def allowed_host(host):
    host = host.strip().strip(".").lower()
    if not host:
        return True
    try:
        return allowed_ip(ipaddress.ip_address(host))
    except ValueError:
        pass
    if "." not in host:
        return True
    if any(host == d or host.endswith("." + d) for d in RESERVED_EXACT_HOSTS):
        return True
    if any(host.endswith(s) for s in RESERVED_HOST_SUFFIXES):
        return True
    return False


def split_authority(authority):
    if "@" in authority:
        userinfo, hostport = authority.rsplit("@", 1)
    else:
        userinfo, hostport = "", authority
    host = hostport
    if host.startswith("["):
        end = host.find("]")
        if end == -1:
            return userinfo, ""
        host = host[1:end]
    elif ":" in host:
        head, tail = host.rsplit(":", 1)
        if tail.isdigit() or tail == "":
            host = head
        else:
            return userinfo, head if "." in head else ""
    return userinfo, host


def line_hash(line):
    return hashlib.sha256(line.strip().encode("utf-8")).hexdigest()[:16]


def scan_file(path, text):
    violations = []
    lines = text.splitlines()

    def record(offset, kind, detail):
        line_no = text.count("\n", 0, offset) + 1
        raw_line = lines[line_no - 1] if 0 < line_no <= len(lines) else ""
        violations.append((path, line_no, line_hash(raw_line), kind, detail))

    for pattern, kind in CREDENTIAL_PATTERNS:
        for m in pattern.finditer(text):
            record(m.start(), kind, m.group(0)[:24])

    if not TEST_SCOPE.search(path):
        return violations

    for m in IPV4_RE.finditer(text):
        raw = m.group(1)
        try:
            ip = ipaddress.ip_address(raw)
        except ValueError:
            continue
        if ip.version == 4 and not allowed_ip(ip):
            record(m.start(), "public IP", raw)

    for m in URL_RE.finditer(text):
        scheme = m.group("scheme").lower()
        rest = m.group("rest")
        if any(ch in rest for ch in "<>{}%$*"):
            continue
        authority = re.split(r"[/?#]", rest, maxsplit=1)[0]
        if not authority:
            continue
        userinfo, host = split_authority(authority)
        if not host or not re.fullmatch(r"[A-Za-z0-9_.:-]+", host):
            continue
        if not allowed_host(host):
            record(m.start(), "external host", f"{scheme}://{host}")
        if userinfo and scheme not in ENCODED_USERINFO_SCHEMES:
            parts = userinfo.split(":", 1)
            if any(part.lower() not in PLACEHOLDER_CREDENTIALS for part in parts):
                record(m.start(), "non-placeholder credential", userinfo)

    for m in HOST_FIELD_RE.finditer(text):
        value = m.group("val")
        if any(ch in value for ch in "<>{}%$*?=/\\ "):
            continue
        host = value
        if ":" in host and not host.startswith("["):
            head, tail = host.rsplit(":", 1)
            if tail.isdigit():
                host = head
        if host.startswith("[") and host.endswith("]"):
            host = host[1:-1]
        if not host:
            continue
        try:
            ip = ipaddress.ip_address(host)
        except ValueError:
            if not re.fullmatch(r"[A-Za-z0-9_.-]+", host):
                continue
            if not allowed_host(host):
                record(m.start(), "external host field", value)
        else:
            if not allowed_ip(ip):
                record(m.start(), "public IP field", value)

    return violations


def tracked_files(root):
    out = subprocess.check_output(["git", "-C", str(root), "ls-files", "-z"])
    return [p.decode("utf-8", "surrogateescape") for p in out.split(b"\0") if p]


def scan_repo(root):
    violations = []
    for rel in tracked_files(root):
        if rel in {SCRIPT_PATH, BASELINE_PATH, "install/security/check-private-keys.sh"}:
            continue
        full = Path(root) / rel
        try:
            raw = full.read_bytes()
        except OSError:
            continue
        if b"\0" in raw:
            continue
        try:
            text = raw.decode("utf-8")
        except UnicodeDecodeError:
            continue
        violations.extend(scan_file(rel, text))
    return violations


def baseline_key(v):
    path, _line, digest, kind, detail = v
    return path, digest, kind, detail


def load_baseline(root):
    path = Path(root) / BASELINE_PATH
    if not path.exists():
        return {}
    counts = {}
    for raw in path.read_text(encoding="utf-8").splitlines():
        if not raw or raw.startswith("#"):
            continue
        parts = raw.split("\t")
        if len(parts) != 5:
            raise SystemExit(f"malformed baseline line: {raw!r}")
        rel, count, digest, kind, detail = parts
        counts[(rel, digest, kind, detail)] = int(count)
    return counts


def filter_baseline(violations, baseline):
    remaining = dict(baseline)
    out = []
    for v in violations:
        key = baseline_key(v)
        if remaining.get(key, 0) > 0:
            remaining[key] -= 1
            continue
        out.append(v)
    return out


def print_baseline():
    counts = {}
    for v in scan_repo(repo):
        key = baseline_key(v)
        counts[key] = counts.get(key, 0) + 1
    print("# Reviewed pre-existing test/fixture placeholders that predate the guard.")
    print("# path<TAB>count<TAB>linehash<TAB>kind<TAB>detail")
    for path, digest, kind, detail in sorted(counts):
        print(f"{path}\t{counts[(path, digest, kind, detail)]}\t{digest}\t{kind}\t{detail}")


def commit_fixture(root, files):
    for rel, content in files.items():
        target = Path(root) / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(content, encoding="utf-8")
    subprocess.run(["git", "-C", str(root), "init", "-q"], check=True)
    subprocess.run(["git", "-C", str(root), "add", "-A"], check=True)
    subprocess.run(
        [
            "git",
            "-C",
            str(root),
            "-c",
            "user.name=fixture",
            "-c",
            "user.email=fixture@example.invalid",
            "commit",
            "-q",
            "-m",
            "fixture",
        ],
        check=True,
    )


def self_test():
    clean_files = {
        "service/clean_test.go": (
            "package service\n"
            'const address = "127.0.0.1:2017"\n'
            'const node = "vless://user:passw0rd@proxy.example:443?sni=example.com#node"\n'
            'const upstream = "192.0.2.53:53"\n'
            'const reserved = `{"server": "proxy.example", "host": "target.test"}`\n'
        )
    }
    bad_cases = [
        ("bad_ip_test.go", 'var server = struct{ Server string }{Server: "45.33.32.156:443"}\n', "45.33.32.156"),
        ("bad_host_test.go", 'const server = `{"server": "proxy.realhost.ru:443"}`\n', "proxy.realhost.ru"),
        ("bad_link_test.go", 'const link = "vless://user:passw0rd@node.realhost.ru:443#n"\n', "node.realhost.ru"),
        ("bad_legacy_ip_test.go", 'const upstream = "8.8.8.8:53"\n', "8.8.8.8"),
        (
            "bad_cred_test.go",
            'const password = "ghp_' + "a" * 36 + '"\n',
            "GitHub token",
        ),
        (
            "bad_cred_url_test.go",
            'const link = "https://admin:hunter2secret@example.test/path"\n',
            "non-placeholder credential",
        ),
    ]

    with tempfile.TemporaryDirectory(prefix="hygiene-clean-") as tmp:
        commit_fixture(tmp, clean_files)
        violations = filter_baseline(scan_repo(tmp), load_baseline(tmp))
        if violations:
            raise SystemExit(f"hygiene self-test rejected clean fixture: {violations}")

    for name, content, need in bad_cases:
        with tempfile.TemporaryDirectory(prefix="hygiene-bad-") as tmp:
            commit_fixture(tmp, {f"service/{name}": content})
            violations = filter_baseline(scan_repo(tmp), load_baseline(tmp))
            if not any(need in " ".join(map(str, v)) for v in violations):
                raise SystemExit(f"hygiene self-test accepted {name}; want violation containing {need!r}: {violations}")


if mode == "--print-baseline":
    print_baseline()
    raise SystemExit(0)

self_test()
if mode == "--self-test":
    print("endpoint guard self-test passed")
    raise SystemExit(0)

violations = filter_baseline(scan_repo(repo), load_baseline(repo))
if violations:
    for path, line, _digest, kind, detail in violations:
        print(f"{path}:{line}: {kind}: {detail}", file=sys.stderr)
    print(
        f"test/fixture content names real endpoints or credentials ({len(violations)} finding(s)); "
        "use loopback and reserved names (.test, example.com, 192.0.2.0/24) or add a reviewed baseline entry",
        file=sys.stderr,
    )
    sys.exit(1)
print("no new real endpoints or credentials in tracked tests and fixtures")
PY
