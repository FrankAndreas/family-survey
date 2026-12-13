"""A picture from a link, fetched only from the public internet: never from the home network the server stands in.

Every hop (the link and each redirect) is checked the same way: http or https on port 80 or 443, the host resolved
once, every address it resolves to public, and then the connection goes to that checked address (with the original
Host header and TLS server name), so a second DNS answer cannot lead somewhere else."""

import ipaddress
import socket
import time
from collections.abc import Callable

import httpx

from .errors import Refused
from .limits import MAX_UPLOAD_BYTES

MAX_REDIRECTS = 3
# For the whole fetch, all hops together
TOTAL_SECONDS = 10.0
USER_AGENT = "family-survey"
PORTS = {80, 443}
DEFAULT_PORTS = {"http": 80, "https": 443}


def is_public(address: str) -> bool:
    """Whether the address is on the public internet: not loopback, private, link-local, CGNAT, multicast, reserved
    or unspecified, also not hidden in an IPv4-mapped IPv6 address."""
    try:
        ip = ipaddress.ip_address(address)
    except ValueError:
        return False
    if isinstance(ip, ipaddress.IPv6Address) and ip.ipv4_mapped is not None:
        ip = ip.ipv4_mapped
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


def _checked_address(host: str, port: int, resolve: Callable[[str, int], list[str]]) -> str:
    """The address to connect to: the host's first, once all of them are public."""
    try:
        addresses = [str(ipaddress.ip_address(host))]
    except ValueError:
        try:
            addresses = resolve(host, port)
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
        headers={"Host": host_header, "User-Agent": USER_AGENT},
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
            address = _checked_address(host, port, resolve)
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise Refused("link_failed")
            request = _pinned_request(client, parsed, host, port, address, remaining)
            try:
                response = client.send(request, stream=True, follow_redirects=False)
                try:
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
