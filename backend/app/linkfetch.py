"""A picture from a link, fetched only from the public internet: never from the home network the server stands in.

Every hop (the link and each redirect) is checked the same way: http or https on port 80 or 443, the host resolved
once, every address it resolves to public, and then the connection goes to that checked address (with the original
Host header and TLS server name), so a second DNS answer cannot lead somewhere else."""

import ipaddress
import socket
import time
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor
from concurrent.futures import TimeoutError as LookupTimeout

import httpx

from .errors import Refused
from .limits import MAX_UPLOAD_BYTES

MAX_REDIRECTS = 3
# For the whole fetch, all hops together
TOTAL_SECONDS = 10.0
USER_AGENT = "family-survey"
PORTS = {80, 443}
DEFAULT_PORTS = {"http": 80, "https": 443}


# NAT64: the well-known prefix carries an IPv4 address in its last 32 bits; the local-use prefix leads into a network
NAT64 = ipaddress.ip_network("64:ff9b::/96")
NAT64_LOCAL = ipaddress.ip_network("64:ff9b:1::/48")
# Deprecated, so never a real web server's: IPv4-compatible (::a.b.c.d) and site-local
IPV4_COMPATIBLE = ipaddress.ip_network("::/96")
SITE_LOCAL = ipaddress.ip_network("fec0::/10")


def is_public(address: str) -> bool:
    """Whether the address is on the public internet: not loopback, private, link-local, CGNAT, multicast, reserved
    or unspecified, also not hidden in an IPv6 address that carries an IPv4 one (mapped, NAT64, 6to4, Teredo)."""
    try:
        ip = ipaddress.ip_address(address)
    except ValueError:
        return False
    if isinstance(ip, ipaddress.IPv6Address):
        if ip in NAT64_LOCAL or ip in IPV4_COMPATIBLE or ip in SITE_LOCAL or ip.teredo is not None:
            return False
        if ip in NAT64:
            ip = ipaddress.IPv4Address(int(ip) & 0xFFFFFFFF)
        elif ip.ipv4_mapped is not None:
            ip = ip.ipv4_mapped
        elif ip.sixtofour is not None:
            ip = ip.sixtofour
    return ip.is_global and not ip.is_multicast


def system_resolve(host: str, port: int) -> list[str]:
    """Every address the host resolves to, in the system's order, each once."""
    found = socket.getaddrinfo(host, port, type=socket.SOCK_STREAM)
    return list(dict.fromkeys(str(info[4][0]) for info in found))


def _parse(url: str | httpx.URL) -> tuple[httpx.URL, str, int]:
    """The link, its host (ASCII) and port, if it may be fetched at all."""
    try:
        parsed = httpx.URL(url)
    except (httpx.InvalidURL, TypeError):
        raise Refused("link_not_allowed") from None
    host = parsed.raw_host.decode("ascii")
    if parsed.scheme not in DEFAULT_PORTS or not host:
        raise Refused("link_not_allowed")
    port = parsed.port or DEFAULT_PORTS[parsed.scheme]
    if port not in PORTS:
        raise Refused("link_not_allowed")
    return parsed, host, port


# Lookups that are given up on keep running in the background until the system's own timeout; a few at most
_lookups = ThreadPoolExecutor(max_workers=4, thread_name_prefix="linkfetch-dns")


def _resolve_within(resolve: Callable[[str, int], list[str]], host: str, port: int, seconds: float) -> list[str]:
    """The lookup, given up after `seconds`: the system's resolver has no time limit of its own."""
    try:
        return _lookups.submit(resolve, host, port).result(timeout=max(seconds, 0))
    except LookupTimeout:
        raise Refused("link_failed") from None


def _checked_address(host: str, port: int, resolve: Callable[[str, int], list[str]], seconds: float) -> str:
    """The address to connect to: the host's first, once all of them are public."""
    try:
        addresses = [str(ipaddress.ip_address(host))]
    except ValueError:
        try:
            addresses = _resolve_within(resolve, host, port, seconds)
        except UnicodeError:
            # Not a valid name (a label over 63 characters, an empty label): the encoding fails before any lookup
            raise Refused("link_not_allowed") from None
        except OSError:
            raise Refused("link_failed") from None
    if not addresses or not all(is_public(a) for a in addresses):
        raise Refused("link_not_allowed")
    return addresses[0]


def _pinned_request(
    client: httpx.Client, parsed: httpx.URL, host: str, port: int, address: str, timeout: float
) -> httpx.Request:
    """A request to the checked address that the server still sees as one for `host` (no credentials sent along)."""
    netloc = f"[{address}]" if ":" in address else address
    target = httpx.URL(f"{parsed.scheme}://{netloc}:{port}").copy_with(raw_path=parsed.raw_path)
    host_header = f"[{host}]" if ":" in host else host
    if port != DEFAULT_PORTS[parsed.scheme]:
        host_header += f":{port}"
    return client.build_request(
        "GET",
        target,
        # identity: a small packed body could unpack to far more than the limit before _body counts it
        headers={"Host": host_header, "User-Agent": USER_AGENT, "Accept-Encoding": "identity"},
        extensions={"sni_hostname": host},
        timeout=timeout,
    )


def _redirect_target(parsed: httpx.URL, location: str) -> httpx.URL:
    try:
        return parsed.copy_with(username=None, password=None).join(location)
    except httpx.InvalidURL:
        raise Refused("link_not_allowed") from None


def _body(response: httpx.Response, deadline: float) -> bytes:
    """The body, read in chunks: refused as soon as it is past the limit or past the deadline."""
    announced = response.headers.get("content-length", "")
    if announced.isdigit() and int(announced) > MAX_UPLOAD_BYTES:
        raise Refused("link_too_big")
    chunks, size = [], 0
    for chunk in response.iter_bytes():
        size += len(chunk)
        if size > MAX_UPLOAD_BYTES:
            raise Refused("link_too_big")
        if time.monotonic() > deadline:
            raise Refused("link_failed")
        chunks.append(chunk)
    return b"".join(chunks)


def fetch(
    url: str,
    *,
    resolve: Callable[[str, int], list[str]] = system_resolve,
    transport: httpx.BaseTransport | None = None,
) -> bytes:
    """The bytes behind the link. Refused: `link_not_allowed` (not http(s) on 80/443, or an address that is not
    public, also after a redirect), `link_failed` (unreachable, an HTTP error, too slow, too many redirects),
    `link_too_big` (past MAX_UPLOAD_BYTES)."""
    deadline = time.monotonic() + TOTAL_SECONDS
    current: str | httpx.URL = url
    # No proxies from the environment: the connection must go to the checked address
    with httpx.Client(transport=transport, follow_redirects=False, trust_env=False, verify=True) as client:
        for _ in range(MAX_REDIRECTS + 1):
            parsed, host, port = _parse(current)
            address = _checked_address(host, port, resolve, deadline - time.monotonic())
            # httpx's timeout applies to each step (connecting, each read), so the deadline is checked between them too
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise Refused("link_failed")
            request = _pinned_request(client, parsed, host, port, address, remaining)
            try:
                response = client.send(request, stream=True, follow_redirects=False)
                try:
                    if time.monotonic() > deadline:
                        raise Refused("link_failed")
                    location = response.headers.get("location")
                    if response.is_redirect and location:
                        # Relative to the link as written, not to the address it went to
                        current = _redirect_target(parsed, location)
                        continue
                    if response.status_code != httpx.codes.OK:
                        raise Refused("link_failed")
                    return _body(response, deadline)
                finally:
                    response.close()
            except httpx.HTTPError:
                raise Refused("link_failed") from None
    raise Refused("link_failed")
