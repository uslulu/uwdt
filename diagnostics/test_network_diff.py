import io
import json
import subprocess
import unittest
from contextlib import redirect_stdout
from unittest.mock import patch

import network_diff as nd

HEADER = "Destination Gateway Flags Netif Expire\n"
IP4 = HEADER + """default 192.0.2.1 UGSc en0
0/1 link#20 USc utun9
128.0/1 link#20 USc utun9
192.0.2.4 192.0.2.1 UGHS en0
192.0.2.5 01:02:03:04:05:06 UHLWI en0 400
"""
IP6 = HEADER + """default fe80::1%en0 UGcIg en0
::/1 link#20 USc utun9
8000::/1 link#20 USc utun9
"""
DNS = """DNS configuration

resolver #1
 domain : secret.test
 nameserver[0] : 192.0.2.8
 nameserver[1] : fe80::1%en0
 reach : 0x00000002 (Reachable)

DNS configuration (for scoped queries)
resolver #1
 nameserver[0] : 2001:db8::1
 if_index : 20 (utun9)
"""


class NetworkDiffTests(unittest.TestCase):
    def test_compare_and_privacy(self):
        with patch.object(nd, "read", side_effect=[
            IP4, IP6, DNS, IP4.replace("192.0.2.1", "192.0.2.2"),
            IP6.replace("utun9", "utun10"), DNS.replace("secret.test", "other.test")
            .replace("2001:db8::1", "2001:db8::2")
        ]):
            baseline = nd.capture()
            report = nd.compare(baseline, nd.capture())
        self.assertEqual(report["status"], "changed")
        delta = report["comparison"]
        self.assertEqual(delta["routes_ipv4"]["split_default"]["before"], 2)
        self.assertEqual(delta["routes_ipv4"]["default"]["removed"], 1)
        self.assertEqual(delta["routes_ipv4"]["static"]["added"], 1)
        self.assertEqual(delta["routes_ipv6"]["split_default"]["removed"], 2)
        self.assertEqual(delta["dns"]["ipv6"]["added"], 1)
        self.assertEqual(delta["dns"]["policy"]["removed"], 1)
        for raw in ("secret", "other.test", "192.0.2", "2001:", "fe80", "utun", "en0"):
            self.assertNotIn(raw, json.dumps(report))
            self.assertNotIn(raw, repr(baseline))

    def test_ignore_transient_entries(self):
        self.assertEqual(nd.routes(IP4, 4), nd.routes(IP4.replace("192.0.2.5", "192.0.2.9"), 4))
        self.assertEqual(nd.dns(DNS), nd.dns(DNS.replace("Reachable", "Unreachable")))
        self.assertNotEqual(nd.dns(DNS), nd.dns("No DNS configuration available\n"))

    def test_malformed_snapshot(self):
        with self.assertRaises(ValueError):
            nd.routes("no table", 6)
        with self.assertRaises(ValueError):
            nd.dns(DNS.replace("192.0.2.8", "broken"))

    def test_failure_does_not_disclose_output(self):
        with patch.object(nd.sys, "platform", "darwin"), patch.object(nd.sys, "argv", ["test", "--check"]), \
                patch.object(nd, "read", side_effect=subprocess.TimeoutExpired("secret", 1)), \
                redirect_stdout(io.StringIO()) as out:
            self.assertEqual(nd.main(), 2)
            self.assertEqual(json.loads(out.getvalue()), {"status": "incomplete"})


if __name__ == "__main__":
    unittest.main()
