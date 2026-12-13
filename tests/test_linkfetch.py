"""A picture from a link: only from public addresses, pinned to the address that was checked. A fake resolver and
httpx.MockTransport stand in for DNS and the web: no test touches the network."""

import threading
import time

import httpx
import picture_samples as samples
import pytest
from api_setup import World

from app import linkfetch, pictures_api
from app.errors import Refused
from app.main import app

PUBLIC = "93.184.215.14"
PUBLIC_2 = "93.184.215.15"


def resolver(table: dict[str, list[str]]):
    def resolve(host: str, port: int) -> list[str]:
        return table[host]

    return resolve


class Recorder:
    """A transport that answers with `handler` and keeps every request it was sent."""

    def __init__(self, handler):
        self.requests: list[httpx.Request] = []
        self.transport = httpx.MockTransport(self._handle)
        self._handler = handler

    def _handle(self, request: httpx.Request) -> httpx.Response:
        self.requests.append(request)
        return self._handler(request)


def code_of(call) -> str:
    with pytest.raises(Refused) as caught:
        call()
    return caught.value.code


def fetch(url, table=None, handler=None):
    rec = Recorder(handler or (lambda request: httpx.Response(200, content=b"bytes")))
    out = linkfetch.fetch(url, resolve=resolver(table or {"example.org": [PUBLIC]}), transport=rec.transport)
    return out, rec


def refused(url, table=None, handler=None):
    """The refusal's code, and what the transport was sent before it."""
    rec = Recorder(handler or (lambda request: httpx.Response(200, content=b"bytes")))
    resolve = resolver(table or {"example.org": [PUBLIC]})
    return code_of(lambda: linkfetch.fetch(url, resolve=resolve, transport=rec.transport)), rec


@pytest.mark.parametrize(
    "address, public",
    [
        ("8.8.8.8", True),
        ("2a00:1450:4001:80b::200e", True),
        ("127.0.0.1", False),
        ("10.1.2.3", False),
        ("172.16.0.1", False),
        ("192.168.1.1", False),
        ("169.254.1.1", False),
        ("100.64.0.1", False),
        ("224.0.0.1", False),
        ("0.0.0.0", False),
        ("240.0.0.1", False),
        ("::1", False),
        ("::", False),
        ("fc00::1", False),
        ("fe80::1", False),
        ("ff02::1", False),
        ("::ffff:192.168.1.1", False),
        ("::ffff:127.0.0.1", False),
        # NAT64 (well-known prefix) of a private and of a public address; the local-use NAT64 prefix
        ("64:ff9b::c0a8:101", False),
        ("64:ff9b::808:808", True),
        ("64:ff9b:1::a00:1", False),
        # 6to4 of a private address; IPv4-compatible (deprecated); site-local (deprecated); Teredo
        ("2002:c0a8:101::1", False),
        ("::192.168.1.1", False),
        ("::8.8.8.8", False),
        ("fec0::1", False),
        ("2001:0:4136:e378:8000:63bf:3fff:fdd2", False),
        ("not an address", False),
    ],
)
def test_is_public(address, public):
    assert linkfetch.is_public(address) is public


def test_fetches_the_body():
    out, rec = fetch("https://example.org/bild.jpg?w=1")
    assert out == b"bytes"
    assert rec.requests[0].url.path == "/bild.jpg" and rec.requests[0].url.query == b"w=1"
    assert rec.requests[0].headers["user-agent"] == "family-survey"


@pytest.mark.parametrize(
    "url",
    [
        "ftp://example.org/bild.jpg",
        "file:///etc/passwd",
        "http://example.org:8080/x.jpg",
        "https://example.org:8443/x.jpg",
        "http:///x.jpg",
        "kein link",
    ],
)
def test_refuses_scheme_and_port(url):
    rec = Recorder(lambda request: httpx.Response(200, content=b"x"))
    assert code_of(lambda: linkfetch.fetch(url, resolve=resolver({}), transport=rec.transport)) == "link_not_allowed"
    assert rec.requests == []


@pytest.mark.parametrize("addresses", [[PUBLIC, "192.168.1.5"], ["192.168.1.5"], ["::ffff:10.0.0.1"], []])
def test_refuses_host_with_any_private_address(addresses):
    rec = Recorder(lambda request: httpx.Response(200, content=b"x"))
    call = lambda: linkfetch.fetch(  # noqa: E731
        "http://example.org/x.jpg", resolve=resolver({"example.org": addresses}), transport=rec.transport
    )
    assert code_of(call) == "link_not_allowed"
    assert rec.requests == []


@pytest.mark.parametrize("url", ["http://192.168.1.1/x.jpg", "http://[::1]/x.jpg", "http://127.0.0.1:80/x.jpg"])
def test_refuses_private_address_literal(url):
    rec = Recorder(lambda request: httpx.Response(200, content=b"x"))
    assert code_of(lambda: linkfetch.fetch(url, resolve=resolver({}), transport=rec.transport)) == "link_not_allowed"
    assert rec.requests == []


def test_unknown_host_is_link_failed():
    def resolve(host, port):
        raise OSError("no such host")

    rec = Recorder(lambda request: httpx.Response(200, content=b"x"))
    assert code_of(lambda: linkfetch.fetch("http://nowhere.example/x", resolve=resolve, transport=rec.transport)) == (
        "link_failed"
    )


def test_connects_to_the_checked_address_with_host_and_sni():
    _, rec = fetch("https://example.org/bild.jpg", {"example.org": [PUBLIC, PUBLIC_2]})
    request = rec.requests[0]
    assert request.url.host == PUBLIC and request.url.scheme == "https"
    assert request.headers["host"] == "example.org"
    assert request.extensions["sni_hostname"] == "example.org"


def test_ipv6_address_is_bracketed():
    _, rec = fetch("http://example.org/x.jpg", {"example.org": ["2a00:1450:4001:80b::200e"]})
    assert rec.requests[0].url.host == "2a00:1450:4001:80b::200e"
    assert rec.requests[0].headers["host"] == "example.org"


def test_credentials_in_the_link_are_not_sent():
    _, rec = fetch("http://user:secret@example.org/x.jpg")
    request = rec.requests[0]
    assert request.headers["host"] == "example.org"
    assert "authorization" not in request.headers and request.url.userinfo == b""


def test_redirect_is_followed_and_checked_again():
    table = {"example.org": [PUBLIC], "cdn.example.net": [PUBLIC_2]}

    def handler(request):
        if request.headers["host"] == "example.org":
            return httpx.Response(302, headers={"Location": "https://cdn.example.net/echt.jpg"})
        return httpx.Response(200, content=b"echt")

    out, rec = fetch("http://example.org/x.jpg", table, handler)
    assert out == b"echt"
    assert [r.url.host for r in rec.requests] == [PUBLIC, PUBLIC_2]
    assert rec.requests[1].headers["host"] == "cdn.example.net"
    assert rec.requests[1].extensions["sni_hostname"] == "cdn.example.net"


def test_relative_redirect_keeps_the_host():
    def handler(request):
        if request.url.path == "/x.jpg":
            return httpx.Response(301, headers={"Location": "/y.jpg"})
        return httpx.Response(200, content=b"y")

    out, rec = fetch("http://example.org/x.jpg", handler=handler)
    assert out == b"y" and rec.requests[1].headers["host"] == "example.org" and rec.requests[1].url.host == PUBLIC


@pytest.mark.parametrize(
    "location", ["http://192.168.1.1/", "http://router.home/", "http://[::ffff:192.168.1.1]/", "file:///etc/passwd"]
)
def test_redirect_into_private_is_refused(location):
    table = {"example.org": [PUBLIC], "router.home": [PUBLIC, "192.168.1.1"]}
    redirect = lambda request: httpx.Response(302, headers={"Location": location})  # noqa: E731
    code, rec = refused("http://example.org/x.jpg", table, redirect)
    assert code == "link_not_allowed"
    # Only the first, public host was ever asked
    assert [r.headers["host"] for r in rec.requests] == ["example.org"]


def test_three_redirects_are_fine():
    def handler(request):
        n = int(request.url.path.strip("/"))
        return httpx.Response(200, content=b"da") if n == 3 else httpx.Response(302, headers={"Location": f"/{n + 1}"})

    out, rec = fetch("http://example.org/0", handler=handler)
    assert out == b"da" and len(rec.requests) == 4


def test_more_than_three_redirects_fail():
    def handler(request):
        n = int(request.url.path.strip("/"))
        return httpx.Response(302, headers={"Location": f"/{n + 1}"})

    code, rec = refused("http://example.org/0", handler=handler)
    assert code == "link_failed"
    assert len(rec.requests) == 4


def test_redirect_without_location_is_link_failed():
    assert code_of(lambda: fetch("http://example.org/x", handler=lambda r: httpx.Response(302))) == "link_failed"


class Chunks(httpx.SyncByteStream):
    """A body without Content-Length, in chunks; counts how many were read."""

    def __init__(self, chunk: bytes, count: int):
        self.chunk, self.count, self.read = chunk, count, 0

    def __iter__(self):
        for _ in range(self.count):
            self.read += 1
            yield self.chunk


def test_stops_past_the_size_limit(monkeypatch):
    monkeypatch.setattr(linkfetch, "MAX_UPLOAD_BYTES", 1000)
    body = Chunks(b"x" * 300, 100)
    assert code_of(lambda: fetch("http://example.org/x", handler=lambda r: httpx.Response(200, stream=body))) == (
        "link_too_big"
    )
    # Stopped at the first chunk past the limit, not after reading everything
    assert body.read == 4


def test_body_at_the_limit_is_fine(monkeypatch):
    monkeypatch.setattr(linkfetch, "MAX_UPLOAD_BYTES", 1000)
    out, _ = fetch("http://example.org/x", handler=lambda r: httpx.Response(200, stream=Chunks(b"x" * 250, 4)))
    assert len(out) == 1000


def test_announced_size_past_the_limit_is_refused_before_reading(monkeypatch):
    monkeypatch.setattr(linkfetch, "MAX_UPLOAD_BYTES", 1000)
    body = Chunks(b"x" * 300, 100)
    handler = lambda r: httpx.Response(200, headers={"Content-Length": "30000"}, stream=body)  # noqa: E731
    assert code_of(lambda: fetch("http://example.org/x", handler=handler)) == "link_too_big"
    assert body.read == 0


def test_timeout_is_link_failed():
    def handler(request):
        raise httpx.ReadTimeout("too slow", request=request)

    assert code_of(lambda: fetch("http://example.org/x", handler=handler)) == "link_failed"


def test_overall_deadline_stops_a_slow_body(monkeypatch):
    now = [0.0]
    monkeypatch.setattr(linkfetch.time, "monotonic", lambda: now[0])

    class Slow(httpx.SyncByteStream):
        def __iter__(self):
            for _ in range(100):
                now[0] += 3
                yield b"x"

    assert code_of(lambda: fetch("http://example.org/x", handler=lambda r: httpx.Response(200, stream=Slow()))) == (
        "link_failed"
    )


def test_slow_redirects_do_not_add_up_past_the_deadline(monkeypatch):
    # Each hop's headers take 6 s: the second hop is never sent, as the 10 s are gone after it
    now = [0.0]
    monkeypatch.setattr(linkfetch.time, "monotonic", lambda: now[0])

    def handler(request):
        now[0] += 6
        return httpx.Response(302, headers={"Location": "/weiter"})

    code, rec = refused("http://example.org/x", handler=handler)
    assert code == "link_failed"
    assert len(rec.requests) == 2


def test_slow_name_lookup_is_link_failed(monkeypatch):
    monkeypatch.setattr(linkfetch, "TOTAL_SECONDS", 0.2)
    release = threading.Event()

    def resolve(host, port):
        release.wait(5)
        return [PUBLIC]

    rec = Recorder(lambda request: httpx.Response(200, content=b"x"))
    started = time.monotonic()
    try:
        assert code_of(lambda: linkfetch.fetch("http://example.org/x", resolve=resolve, transport=rec.transport)) == (
            "link_failed"
        )
        assert time.monotonic() - started < 2
    finally:
        release.set()
    assert rec.requests == []


def test_asks_for_the_body_unpacked():
    # A small packed body can unpack to far more than the limit before it is counted
    _, rec = fetch("https://example.org/bild.jpg")
    assert rec.requests[0].headers["accept-encoding"] == "identity"


def test_connection_error_is_link_failed():
    def handler(request):
        raise httpx.ConnectError("refused", request=request)

    assert code_of(lambda: fetch("http://example.org/x", handler=handler)) == "link_failed"


@pytest.mark.parametrize("status", [404, 500, 204])
def test_http_error_is_link_failed(status):
    assert code_of(lambda: fetch("http://example.org/x", handler=lambda r: httpx.Response(status))) == "link_failed"


# The route


@pytest.fixture
def w(client, family_hub):
    return World(client, family_hub)


@pytest.fixture
def served(monkeypatch):
    """The route's fetcher answers from this dict (link → bytes) instead of the web."""
    pages: dict[str, bytes] = {}
    app.dependency_overrides[pictures_api.get_fetcher] = lambda: lambda url: pages[url]
    yield pages
    app.dependency_overrides.pop(pictures_api.get_fetcher, None)


def test_route_stores_fetched_picture(w, served):
    served["https://example.org/bild.jpg"] = samples.jpeg()
    r = w.call("Admin", "POST", "/api/pictures/from-link", json={"url": "https://example.org/bild.jpg"})
    assert r.status_code == 201, r.text
    out = r.json()
    assert out["label"] == "" and out["width"] == 300 and out["uses"] == 0
    listed = w.call("Admin", "GET", "/api/pictures").json()
    assert [p["id"] for p in listed] == [out["id"]]


def test_route_html_page_is_picture_unreadable(w, served):
    served["https://example.org/seite"] = b"<!doctype html><html><body>Hallo</body></html>"
    r = w.call("Admin", "POST", "/api/pictures/from-link", json={"url": "https://example.org/seite"})
    assert r.status_code == 422 and r.json()["detail"] == "picture_unreadable"
    assert w.call("Admin", "GET", "/api/pictures").json() == []


def test_route_answers_the_fetch_refusal(w):
    def refuse(url):
        raise Refused("link_not_allowed")

    app.dependency_overrides[pictures_api.get_fetcher] = lambda: refuse
    try:
        r = w.call("Admin", "POST", "/api/pictures/from-link", json={"url": "http://192.168.1.1/"})
    finally:
        app.dependency_overrides.pop(pictures_api.get_fetcher, None)
    assert r.status_code == 400 and r.json()["detail"] == "link_not_allowed"


def test_route_needs_a_login(client, served):
    assert client.post("/api/pictures/from-link", json={"url": "https://example.org/bild.jpg"}).status_code == 401


BAD_NAMES = ["a" * 64 + ".com", "a..b"]


@pytest.mark.parametrize("name", BAD_NAMES)
def test_host_that_cannot_be_a_name_is_not_allowed(name):
    # The real resolver: the name's encoding fails before any lookup, so no network
    rec = Recorder(lambda request: httpx.Response(200, content=b"x"))
    resolve = linkfetch.system_resolve
    call = lambda: linkfetch.fetch(f"http://{name}/x", resolve=resolve, transport=rec.transport)  # noqa: E731
    assert code_of(call) == "link_not_allowed"
    assert rec.requests == []


@pytest.mark.parametrize("name", BAD_NAMES)
def test_redirect_to_a_host_that_cannot_be_a_name_is_not_allowed(name):
    def resolve(host, port):
        return [PUBLIC] if host == "example.org" else linkfetch.system_resolve(host, port)

    rec = Recorder(lambda request: httpx.Response(302, headers={"Location": f"http://{name}/x"}))
    call = lambda: linkfetch.fetch("http://example.org/x", resolve=resolve, transport=rec.transport)  # noqa: E731
    assert code_of(call) == "link_not_allowed"
    assert [r.headers["host"] for r in rec.requests] == ["example.org"]
