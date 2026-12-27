#!/usr/bin/python3
"""Compare macOS routing and DNS snapshots locally. No files or network probes."""
import argparse
import hashlib
import ipaddress
import json
import os
import re
import subprocess
import sys
from collections import Counter

# Only per-run opaque equality tokens survive collection. Never export tokens.
_KEY = os.urandom(32)


def token(*fields):
    data = json.dumps(fields, ensure_ascii=False).encode()
    return hashlib.blake2b(data, key=_KEY, digest_size=16).digest()


def read(*command):
    result = subprocess.run(command, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            stderr=subprocess.DEVNULL, timeout=8, check=True,
                            env={"LC_ALL": "C", "PATH": "/usr/bin:/usr/sbin:/bin:/sbin"})
    return result.stdout.decode()


def routes(text, family):
    result = {"default": Counter(), "split_default": Counter(), "static": Counter()}
    halves = ({head + ".0" * n + "/1" for head in ("0", "128") for n in range(4)} if family == 4
              else {"::/1", "8000::/1"})
    header = False
    for line in text.splitlines():
        fields = line.split()
        if not header:
            header = fields[:4] == ["Destination", "Gateway", "Flags", "Netif"]
            continue
        if not fields:
            continue
        if len(fields) < 4:
            raise ValueError()
        destination, gateway, flags, interface = fields[:4]
        if destination in ("default", "0/0", "0.0.0.0/0", "::/0"):
            group = "default"
        elif destination in halves:
            group = "split_default"
        elif "S" in flags and "L" not in flags and "W" not in flags:
            group = "static"
        else:
            continue
        # Ignore dynamic flags and expiry times. Preserve path, scope,
        # reject and blackhole semantics. Scoped defaults may coexist.
        policy = "".join(c for c in "IRB" if c in flags)
        result[group][token(destination, gateway, interface, policy)] += 1
    if not header:
        raise ValueError()
    return result


def dns(text):
    result = {"ipv4": Counter(), "ipv6": Counter(), "policy": Counter()}
    if text.strip() == "No DNS configuration available":
        return result
    if not text.startswith("DNS configuration"):
        raise ValueError()
    section = None
    resolver = None
    for raw in text.splitlines():
        line = raw.strip()
        if line.startswith("DNS configuration"):
            section = line
            resolver = None
        elif line.startswith("resolver #"):
            resolver = line
        elif line:
            field, sep, value = line.partition(":")
            if not sep or resolver is None:
                raise ValueError()
            field, value = field.strip(), value.strip()
            if field == "reach":
                continue
            if re.fullmatch(r"nameserver\[\d+\]", field):
                group = "ipv" + str(ipaddress.ip_address(value.split("%")[0]).version)
            else:
                group = "policy"
            result[group][token(section, resolver, field, value)] += 1
    if resolver is None:
        raise ValueError()
    return result


def capture():
    return {"routes_ipv4": routes(read("/usr/sbin/netstat", "-nrW", "-f", "inet"), 4),
            "routes_ipv6": routes(read("/usr/sbin/netstat", "-nrW", "-f", "inet6"), 6),
            "dns": dns(read("/usr/sbin/scutil", "--dns"))}


def compare(before, after):
    changes = {}
    for category, groups in before.items():
        changes[category] = {}
        for group, old in groups.items():
            new = after[category][group]
            changes[category][group] = {"before": sum(old.values()), "after": sum(new.values()),
                                        "added": sum((new - old).values()),
                                        "removed": sum((old - new).values())}
    return {"status": "unchanged" if before == after else "changed", "comparison": changes}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="compare two immediate snapshots")
    args = parser.parse_args()
    if sys.platform != "darwin":
        print('{"status":"unsupported"}')
        return 2
    try:
        before = capture()
        if not args.check:
            print("Снимок готов. Нажмите Enter после проверяемого действия.", file=sys.stderr)
            input()
        report = compare(before, capture())
    except (OSError, ValueError, subprocess.SubprocessError, EOFError, KeyboardInterrupt):
        print('{"status":"incomplete"}')
        return 2
    print(json.dumps(report, indent=2))
    return int(report["status"] == "changed")


if __name__ == "__main__":
    sys.exit(main())
