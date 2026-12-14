"""The contract check's API session (scripts/contract-check.sh starts the hub and both backends, then runs this).

Sets up invented people in a family hub (fresh, Admin PIN 1111), runs the same session against each backend and
compares the answers: status, the headers that matter, JSON bodies with uuids (numbered in the order they appear),
times (to their shape: with or without microseconds) and byte counts normalised; 422 by status and the
`Value error, <code>` codes only; pictures by type and size (± 1 px). Standard library only.

    python3 scripts/contract_session.py --hub http://localhost:8132 \
        python=http://localhost:8102 go=http://localhost:8103
"""

import argparse
import json
import re
import struct
import sys
import urllib.error
import urllib.request
import uuid
import zlib
from pathlib import Path

ADMIN_PIN = "1111"
PIN = "2468"
HUB_HEADERS = {"X-Requested-With": "hub"}
FIXTURES = Path(__file__).resolve().parent.parent / "e2e" / "fixtures"
HEADERS = ("Content-Type", "Cache-Control", "X-Hub-Renew", "WWW-Authenticate")
UUID = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
TIME = re.compile(r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?$")


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


OPENER = urllib.request.build_opener(NoRedirect())


def request(method, url, body=None, headers=None, content_type="application/json"):
    """(status, headers, body bytes); never raises on an HTTP status."""
    data = None
    headers = dict(headers or {})
    if body is not None:
        data = body if isinstance(body, bytes) else json.dumps(body).encode()
        headers["Content-Type"] = content_type
    req = urllib.request.Request(url, data=data, method=method, headers=headers)
    try:
        with OPENER.open(req, timeout=30) as resp:
            return resp.status, resp.headers, resp.read()
    except urllib.error.HTTPError as e:
        return e.code, e.headers, e.read()


# --- the hub: people and their logins --------------------------------------------------------------------------


def hub_login(hub, name, pin):
    """The person's hub_session token and the cookies the hub needs for changes."""
    status, headers, body = request("POST", f"{hub}/api/login", {"name": name, "pin": pin}, HUB_HEADERS)
    if status != 200:
        sys.exit(f"hub login of {name}: {status} {body[:200]!r}")
    cookies = [c.split(";")[0] for c in headers.get_all("Set-Cookie") or []]
    session = next(c for c in cookies if c.startswith("hub_session="))
    return session.split("=", 1)[1], "; ".join(c for c in cookies if c.startswith(("hub_session=", "hub_manage=")))


def as_admin(hub, method, path, body=None):
    _, cookies = hub_login(hub, "Admin", ADMIN_PIN)
    status, _, answer = request(method, f"{hub}{path}", body, {**HUB_HEADERS, "Cookie": cookies})
    if status >= 300:
        sys.exit(f"hub {method} {path}: {status} {answer[:200]!r}")
    return json.loads(answer)


def set_up_hub(hub):
    """Invented people: Pat (parent, the author), Kim (child, asked), Sam (parent, never asked), Noa (no access)."""
    ids = {}
    for name, role in (("Pat", "PARENT"), ("Kim", "CHILD"), ("Sam", "PARENT"), ("Noa", "PARENT")):
        ids[name] = as_admin(hub, "POST", "/api/people", {"name": name, "pin": PIN, "role": role})["id"]
    admin = next(p for p in as_admin(hub, "GET", "/api/people") if p["name"] == "Admin")
    people = [admin["id"], ids["Pat"], ids["Kim"], ids["Sam"]]
    as_admin(hub, "POST", "/api/tiles", {"name": "Umfragen", "local_url": "http://localhost", "app_key": "survey",
                                         "people": people})
    return {name: hub_login(hub, name, PIN)[0] for name in ids}


# --- pictures ----------------------------------------------------------------------------------------------------


def png(width, height, rgb):
    """A plain-colour PNG, made without Pillow."""
    row = b"\x00" + bytes(rgb) * width
    raw = zlib.compress(row * height, 9)

    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    header = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", raw) + chunk(b"IEND", b"")


def webp_size(data):
    """(width, height) of a WebP, or None when it is none."""
    if len(data) < 30 or data[:4] != b"RIFF" or data[8:12] != b"WEBP":
        return None
    kind = data[12:16]
    if kind == b"VP8 ":
        w, h = struct.unpack("<HH", data[26:30])
        return w & 0x3FFF, h & 0x3FFF
    if kind == b"VP8L":
        b = int.from_bytes(data[21:25], "little")
        return (b & 0x3FFF) + 1, ((b >> 14) & 0x3FFF) + 1
    if kind == b"VP8X":
        return int.from_bytes(data[24:27], "little") + 1, int.from_bytes(data[27:30], "little") + 1
    return None


def multipart(fields, file_name, data, mime):
    boundary = uuid.uuid4().hex
    parts = []
    for name, value in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'.encode())
    parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{file_name}"\r\n'
                 f"Content-Type: {mime}\r\n\r\n".encode() + data + b"\r\n")
    parts.append(f"--{boundary}--\r\n".encode())
    return b"".join(parts), f"multipart/form-data; boundary={boundary}"


# --- the session -------------------------------------------------------------------------------------------------


class Session:
    """One backend's run: every answer recorded under its step's name."""

    def __init__(self, base, tokens):
        self.base = base
        self.tokens = tokens
        self.records = []

    def call(self, step, who, method, path, body=None, headers=None, content_type="application/json", raw=False):
        headers = dict(headers or {})
        if who:
            headers.setdefault("Authorization", f"Bearer {self.tokens[who]}")
        status, answer_headers, answer = request(method, f"{self.base}{path}", body, headers, content_type)
        record = {"step": step, "status": status,
                  "headers": {h: answer_headers.get(h) for h in HEADERS if answer_headers.get(h) is not None}}
        if raw:
            record["picture"] = webp_size(answer)
        elif answer:
            try:
                record["body"] = json.loads(answer)
            except ValueError:
                record["body"] = answer.decode(errors="replace")
        self.records.append(record)
        return record.get("body")

    def upload(self, step, who, file_name, data, mime, **fields):
        body, content_type = multipart(fields, file_name, data, mime)
        return self.call(step, who, "POST", "/api/pictures", body, content_type=content_type)


def run(base, tokens):
    s = Session(base, tokens)
    s.call("health", None, "GET", "/health")
    s.call("no login", None, "GET", "/api/me")
    s.call("bad login", None, "GET", "/api/me", headers={"Authorization": "Bearer not-a-hub-token"})
    s.call("no access", "Noa", "GET", "/api/me")
    for name in ("Pat", "Kim", "Sam"):
        s.call(f"me {name}", name, "GET", "/api/me")
    s.call("config", "Pat", "GET", "/api/config")
    s.call("survey schema", "Pat", "GET", "/api/survey-schema")
    users = s.call("users", "Pat", "GET", "/api/users")
    ids = {u["name"]: u["id"] for u in users}

    # A yes/no survey: answered, reworded while open, checked again, closed, sent again
    created = s.call("create", "Pat", "POST", "/api/surveys", {
        "title": "  Ferien  ", "items": ["Meer", "Berge", "Stadt"], "participants": [ids["Kim"], ids["Pat"]]})
    sid = created["id"]
    s.call("home Pat", "Pat", "GET", "/api/home")
    s.call("home Kim", "Kim", "GET", "/api/home")
    view = s.call("view Kim", "Kim", "GET", f"/api/surveys/{sid}")
    items = view["round"]["items"]
    answers = [{"item_id": i["item_id"], "value": v, "changed_at": i["changed_at"]}
               for i, v in zip(items, ("yes", "maybe", "no"))]
    s.call("answer Kim", "Kim", "PUT", f"/api/surveys/{sid}/answers", {"round": 1, "answers": answers})
    s.call("answer incomplete", "Pat", "PUT", f"/api/surveys/{sid}/answers", {"round": 1, "answers": answers[:1]})
    s.call("answer bad value", "Kim", "PUT", f"/api/surveys/{sid}/answers",
           {"round": 1, "answers": [{**answers[0], "value": "perhaps"}]})
    s.call("answer wrong round", "Kim", "PUT", f"/api/surveys/{sid}/answers", {"round": 2, "answers": answers})
    s.call("reword", "Pat", "PATCH", f"/api/surveys/{sid}/round", {
        "title": "Ferien 2027", "items": [{"item_id": i["item_id"], "text": t}
                                          for i, t in zip(items, ("Meer", "Hohe Berge", "Stadt"))]})
    view = s.call("view Kim after rewording", "Kim", "GET", f"/api/surveys/{sid}")
    s.call("answer from the old view", "Kim", "PUT", f"/api/surveys/{sid}/answers", {"round": 1, "answers": answers})
    answers = [{"item_id": i["item_id"], "value": "yes", "changed_at": i["changed_at"]} for i in view["round"]["items"]]
    s.call("answer again", "Kim", "PUT", f"/api/surveys/{sid}/answers", {"round": 1, "answers": answers})
    s.call("results while open", "Pat", "GET", f"/api/surveys/{sid}/results")
    s.call("results by a participant", "Kim", "GET", f"/api/surveys/{sid}/results")
    s.call("stranger", "Sam", "GET", f"/api/surveys/{sid}")
    s.call("stranger results", "Sam", "GET", f"/api/surveys/{sid}/results")
    s.call("malformed id", "Pat", "GET", "/api/surveys/not-an-id")
    s.call("upper-case id", "Pat", "GET", f"/api/surveys/{sid.upper()}")
    s.call("add and remove", "Pat", "PATCH", f"/api/surveys/{sid}/round", {"add": [ids["Sam"]], "remove": []})
    s.call("close", "Pat", "POST", f"/api/surveys/{sid}/round/close")
    s.call("close again", "Pat", "POST", f"/api/surveys/{sid}/round/close")
    s.call("answer after close", "Kim", "PUT", f"/api/surveys/{sid}/answers", {"round": 1, "answers": answers})
    s.call("participant after close", "Kim", "GET", f"/api/surveys/{sid}")
    first = view["round"]["items"]
    s.call("send again", "Pat", "POST", f"/api/surveys/{sid}/rounds", {
        "title": "Ferien 2027", "participants": [ids["Kim"], ids["Sam"]],
        "items": [{"item_id": first[0]["item_id"], "text": "Am Meer"}, {"item_id": first[1]["item_id"],
                                                                       "text": "Hohe Berge"},
                  {"item_id": None, "text": "Wandern"}],
        "sections": [{"title": "Wo", "start": 0}, {"title": "Was", "start": 2}]})
    s.call("send again while open", "Pat", "POST", f"/api/surveys/{sid}/rounds",
           {"title": "x", "participants": [ids["Kim"]], "items": [{"item_id": None, "text": "y"}]})
    view = s.call("view round 2", "Sam", "GET", f"/api/surveys/{sid}")
    answers = [{"item_id": i["item_id"], "value": "no", "changed_at": i["changed_at"]} for i in view["round"]["items"]]
    s.call("answer round 2", "Sam", "PUT", f"/api/surveys/{sid}/answers", {"round": 2, "answers": answers})
    s.call("rename section", "Pat", "PATCH", f"/api/surveys/{sid}/round",
           {"sections": [{"position": 1, "title": "Was tun"}]})
    s.call("close round 2", "Pat", "POST", f"/api/surveys/{sid}/round/close")
    s.call("results of two rounds", "Pat", "GET", f"/api/surveys/{sid}/results")
    s.call("past participant", "Kim", "GET", f"/api/surveys/{sid}")

    # Validation and refusals
    s.call("create empty title", "Pat", "POST", "/api/surveys",
           {"title": " ", "items": ["a"], "participants": [ids["Kim"]]})
    s.call("create no items", "Pat", "POST", "/api/surveys", {"title": "t", "items": [], "participants": [ids["Kim"]]})
    s.call("create too long", "Pat", "POST", "/api/surveys",
           {"title": "t" * 500, "items": ["a"], "participants": [ids["Kim"]]})
    s.call("create unknown person", "Pat", "POST", "/api/surveys",
           {"title": "t", "items": ["a"], "participants": [99999]})
    s.call("create missing participants", "Pat", "POST", "/api/surveys", {"title": "t", "items": ["a"]})
    s.call("create empty section", "Pat", "POST", "/api/surveys", {
        "title": "t", "items": ["a", "b"], "participants": [ids["Kim"]],
        "sections": [{"title": "Eins", "start": 0}, {"title": "Zwei", "start": 2}]})
    s.call("invalid json", "Pat", "POST", "/api/surveys", b"{not json")
    s.call("csrf", None, "POST", "/api/surveys", {"title": "t", "items": ["a"], "participants": [ids["Kim"]]},
           headers={"Cookie": f"hub_session={tokens['Pat']}"})
    s.call("cookie login", None, "GET", "/api/me", headers={"Cookie": f"hub_session={tokens['Pat']}"})

    # A draft with sections, saved twice and sent
    draft = s.call("draft", "Pat", "POST", "/api/drafts",
                   {"title": "Grillfest", "items": ["Samstag", ""], "sections": [{"title": "Tag", "start": 0}]})
    did = draft["id"]
    s.call("draft view", "Pat", "GET", f"/api/surveys/{did}")
    s.call("draft invisible", "Kim", "GET", f"/api/surveys/{did}")
    s.call("draft save", "Pat", "PUT", f"/api/drafts/{did}", {
        "title": "Grillfest", "items": ["Samstag", "Sonntag", "Würste", "Gemüse"],
        "sections": [{"title": "Tag", "start": 0}, {"title": "Essen", "start": 2}]})
    s.call("home with draft", "Pat", "GET", "/api/home")
    s.call("draft round actions", "Pat", "POST", f"/api/surveys/{did}/round/close")
    s.call("draft send nobody", "Pat", "POST", f"/api/drafts/{did}/send", {"participants": []})
    s.call("draft send", "Pat", "POST", f"/api/drafts/{did}/send", {"participants": [ids["Kim"]]})
    s.call("draft send again", "Pat", "POST", f"/api/drafts/{did}/send", {"participants": [ids["Kim"]]})
    s.call("sent draft view Kim", "Kim", "GET", f"/api/surveys/{did}")

    # Pictures: uploads (one shrunk), the collection, a picture survey, delete with its pictures
    blue = s.upload("upload blue", "Pat", "blue.jpg", (FIXTURES / "blue.jpg").read_bytes(), "image/jpeg")
    yellow = s.upload("upload yellow", "Pat", "yellow.jpg", (FIXTURES / "yellow.jpg").read_bytes(), "image/jpeg",
                      label="Gelb")
    big = s.upload("upload big png", "Pat", "gross.png", png(2400, 1000, (30, 140, 90)), "image/png")
    s.upload("upload same again", "Pat", "blue.jpg", (FIXTURES / "blue.jpg").read_bytes(), "image/jpeg")
    s.upload("upload not a picture", "Pat", "notes.txt", b"just text", "text/plain")
    s.upload("upload label too long", "Pat", "blue.jpg", (FIXTURES / "blue.jpg").read_bytes(), "image/jpeg",
             label="x" * 500)
    s.call("upload without file", "Pat", "POST", "/api/pictures", *multipart_without_file())
    s.call("picture edit", "Pat", "PATCH", f"/api/pictures/{blue['id']}", {"label": " Blau ", "category": "Farben"})
    s.call("picture edit category", "Pat", "PATCH", f"/api/pictures/{yellow['id']}", {"category": "FARBEN"})
    s.call("pictures", "Pat", "GET", "/api/pictures")
    s.call("pictures by category", "Pat", "GET", "/api/pictures?category=farben")
    s.call("pictures search", "Pat", "GET", "/api/pictures?q=GEL")
    s.call("pictures uncategorised", "Pat", "GET", "/api/pictures?category=")
    s.call("categories", "Pat", "GET", "/api/pictures/categories")
    s.call("usage", "Pat", "GET", "/api/pictures/usage")
    s.call("picture bytes", "Pat", "GET", f"/api/pictures/{big['id']}", raw=True)
    s.call("picture thumb", "Pat", "GET", f"/api/pictures/{big['id']}?size=thumb", raw=True)
    s.call("picture bad size", "Pat", "GET", f"/api/pictures/{big['id']}?size=huge")
    s.call("picture of another", "Kim", "GET", f"/api/pictures/{blue['id']}")
    s.call("picture link refused", "Pat", "POST", "/api/pictures/from-link", {"url": "http://127.0.0.1/x.jpg"})
    s.call("picture link bad scheme", "Pat", "POST", "/api/pictures/from-link", {"url": "ftp://example.org/x.jpg"})
    pair = {"picture_a": blue["id"], "picture_b": yellow["id"], "label_a": "Blau", "label_b": "Gelb"}
    picture_survey = s.call("picture survey", "Pat", "POST", "/api/surveys", {
        "title": "Farben", "kind": "pictures", "question": "Welche gefällt dir besser?",
        "pairs": [pair, {"picture_a": big["id"], "picture_b": blue["id"]}], "participants": [ids["Kim"]]})
    pid = picture_survey["id"]
    s.call("picture survey same picture", "Pat", "POST", "/api/surveys", {
        "title": "x", "kind": "pictures", "question": "q",
        "pairs": [{"picture_a": blue["id"], "picture_b": blue["id"]}], "participants": [ids["Kim"]]})
    view = s.call("picture survey Kim", "Kim", "GET", f"/api/surveys/{pid}")
    s.call("picture of the open round", "Kim", "GET", f"/api/pictures/{yellow['id']}?size=thumb", raw=True)
    s.call("picture survey stranger", "Sam", "GET", f"/api/pictures/{yellow['id']}")
    s.call("yes on a picture survey", "Kim", "PUT", f"/api/surveys/{pid}/answers", {"round": 1, "answers": [
        {"item_id": i["item_id"], "value": "yes", "changed_at": i["changed_at"]} for i in view["round"]["items"]]})
    s.call("picture answers", "Kim", "PUT", f"/api/surveys/{pid}/answers", {"round": 1, "answers": [
        {"item_id": i["item_id"], "value": v, "changed_at": i["changed_at"]}
        for i, v in zip(view["round"]["items"], ("a", "b"))]})
    s.call("picture labels", "Pat", "PATCH", f"/api/surveys/{pid}/round", {
        "labels": [{"item_id": view["round"]["items"][0]["item_id"], "label_a": "Blau", "label_b": "Sonnengelb"}]})
    s.call("picture results", "Pat", "GET", f"/api/surveys/{pid}/results")
    s.call("picture in use", "Pat", "DELETE", f"/api/pictures/{blue['id']}")
    s.call("pictures with uses", "Pat", "GET", "/api/pictures")
    s.call("delete bad pictures value", "Pat", "DELETE", f"/api/surveys/{pid}?pictures=keep")
    s.call("delete by another", "Kim", "DELETE", f"/api/surveys/{pid}")
    s.call("delete with pictures", "Pat", "DELETE", f"/api/surveys/{pid}?pictures=delete")
    s.call("deleted survey", "Pat", "GET", f"/api/surveys/{pid}")
    s.call("pictures after delete", "Pat", "GET", "/api/pictures")
    s.call("usage after delete", "Pat", "GET", "/api/pictures/usage")
    s.call("delete yes/no survey", "Pat", "DELETE", f"/api/surveys/{sid}")
    s.call("home at the end", "Pat", "GET", "/api/home")
    return s.records


def multipart_without_file():
    boundary = uuid.uuid4().hex
    body = f'--{boundary}\r\nContent-Disposition: form-data; name="label"\r\n\r\nx\r\n--{boundary}--\r\n'.encode()
    return body, None, f"multipart/form-data; boundary={boundary}"


# --- comparing ---------------------------------------------------------------------------------------------------


def normalise(value, uuids):
    """uuids numbered in the order they appear, times (by their shape) and byte counts as placeholders."""
    if isinstance(value, dict):
        return {k: "<bytes>" if k == "bytes" and isinstance(v, int) else normalise(v, uuids)
                for k, v in value.items()}
    if isinstance(value, list):
        return [normalise(v, uuids) for v in value]
    if isinstance(value, str):
        if UUID.match(value.lower()):
            return uuids.setdefault(value.lower(), f"<uuid{len(uuids) + 1}>")
        if m := TIME.match(value):
            # The shape stays: FastAPI writes microseconds (6 digits) only when they are not zero
            return f"<time.{len(m.group(1)) - 1}>" if m.group(1) else "<time>"
    return value


def comparable(record, uuids):
    out = {"status": record["status"], "headers": record["headers"]}
    if "picture" in record:
        out["picture"] = record["picture"]
    body = record.get("body")
    if record["status"] == 422 and isinstance(body, dict) and isinstance(body.get("detail"), list):
        # Request validation: the status and the codes the page reads (Value error, <code>), not Pydantic's wording
        out["codes"] = sorted(m.group(1) for e in body["detail"]
                              if (m := re.search(r"Value error, (\w+)", str(e.get("msg", "")))))
    elif body is not None:
        out["body"] = normalise(body, uuids)
    return out


def differences(a, b, path=""):
    """Paths where a and b differ; widths and heights (also a picture's size) may differ by 1 px."""
    if isinstance(a, dict) and isinstance(b, dict):
        found = []
        for key in sorted(set(a) | set(b)):
            if key not in a or key not in b:
                found.append(f"{path}/{key}: only in {'first' if key in a else 'second'}")
            else:
                found += differences(a[key], b[key], f"{path}/{key}")
        return found
    if isinstance(a, list) and isinstance(b, list):
        if path.endswith("/picture") and len(a) == len(b) == 2:
            return [] if all(abs(x - y) <= 1 for x, y in zip(a, b)) else [f"{path}: {a} != {b}"]
        if len(a) != len(b):
            return [f"{path}: {len(a)} entries != {len(b)}"]
        return [d for i, (x, y) in enumerate(zip(a, b)) for d in differences(x, y, f"{path}/{i}")]
    if path.rsplit("/", 1)[-1] in ("width", "height") and isinstance(a, int) and isinstance(b, int):
        return [] if abs(a - b) <= 1 else [f"{path}: {a} != {b}"]
    return [] if a == b else [f"{path}: {a!r} != {b!r}"]


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--hub", required=True)
    parser.add_argument("backends", nargs=2, metavar="NAME=URL")
    parser.add_argument("--dump", help="folder to write each backend's normalised answers to (JSON)")
    args = parser.parse_args()
    tokens = set_up_hub(args.hub)
    runs = {}
    for spec in args.backends:
        name, url = spec.split("=", 1)
        uuids = {}
        runs[name] = [(r["step"], comparable(r, uuids)) for r in run(url.rstrip("/"), tokens)]
        if args.dump:
            Path(args.dump, f"{name}.json").write_text(json.dumps(runs[name], indent=1, ensure_ascii=False))
    (first, a), (second, b) = runs.items()
    if len(a) != len(b):
        print(f"{first} gave {len(a)} answers, {second} {len(b)}")
        return 1
    found = 0
    for (step, x), (_, y) in zip(a, b):
        for d in differences(x, y):
            print(f"{step}: {d}  ({first} vs {second})")
            found += 1
    print(f"{len(a)} answers compared, {found} difference(s)")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
