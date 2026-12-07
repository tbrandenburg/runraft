"""Bounded DNS/TCP/HTTPS/SSH-banner checks; no authentication or forwarding."""
import concurrent.futures
import json
import socket
import ssl
import time

CHECKS = [
    ("api.github.com", 443, "tls"),
    ("github.com", 443, "tls"),
    ("bore.pub", 7835, "tcp"),
    ("serveo.net", 22, "ssh"),
    ("serveo.net", 443, "ssh"),
    ("api.trycloudflare.com", 443, "tls"),
    ("region1.v2.argotunnel.com", 7844, "tcp"),
]


def probe(check):
    host, port, protocol = check
    result = {"host": host, "port": port, "protocol": protocol}
    start = time.monotonic()
    try:
        addresses = socket.getaddrinfo(host, port, type=socket.SOCK_STREAM)
        result["addresses"] = sorted({entry[4][0] for entry in addresses})
    except OSError as exc:
        result.update(dns="failed", error=str(exc))
        return result
    result["dns"] = "ok"
    # Test each address family without depending on getaddrinfo order.
    entries = {}
    for family, kind, proto, _, addr in addresses:
        entries.setdefault(family, (family, kind, proto, addr))
    attempts = []
    for family, kind, proto, addr in entries.values():
        attempt = {"address": addr[0], "family": socket.AddressFamily(family).name}
        stage = "tcp"
        try:
            with socket.socket(family, kind, proto) as sock:
                sock.settimeout(4)
                sock.connect(addr)
                attempt["tcp"] = "ok"
                stage = protocol
                if protocol == "ssh":
                    sock.sendall(b"SSH-2.0-RunRaftDiagnostic\r\n")
                    banner = sock.recv(256)
                    attempt["ssh_banner"] = banner.split(b"\n")[0].decode("ascii", "replace")
                elif protocol == "tls":
                    with ssl.create_default_context().wrap_socket(sock, server_hostname=host) as tls:
                        attempt["tls"] = tls.version()
        except OSError as exc:
            attempt.update(failed_stage=stage, error_type=type(exc).__name__, error=str(exc))
        attempts.append(attempt)
    result["attempts"] = attempts
    result["elapsed_ms"] = round((time.monotonic() - start) * 1000)
    return result


if __name__ == "__main__":
    with concurrent.futures.ThreadPoolExecutor(max_workers=7) as pool:
        for record in pool.map(probe, CHECKS):
            print(json.dumps(record), flush=True)
