"""Shared setup of the API tests: Admin writes, Lena answers, Tim is not asked, Mia is a spare."""

import helpers


class World:
    def __init__(self, client, family_hub):
        family_hub.add("Lena", "CHILD")
        family_hub.add("Tim", "CHILD")
        family_hub.add("Mia", "CHILD")
        self.client = client
        self.h = {n: helpers.login(client, n) for n in ("Admin", "Lena", "Tim", "Mia")}
        self.id = {n: client.get("/api/me", headers=self.h[n]).json()["id"] for n in self.h}

    def call(self, who, method, url, **kw):
        # Bearer logins need no CSRF header; the cookie test sends its own
        return self.client.request(method, url, headers=self.h[who], **kw)

    def create(self, participants=("Lena",), items=("Strand", "Zoo"), title="Ausflug", author="Admin"):
        r = self.call(
            author, "POST", "/api/surveys",
            json={"title": title, "items": list(items), "participants": [self.id[n] for n in participants]},
        )
        assert r.status_code == 201, r.text
        return r.json()["id"]

    def view(self, who, sid):
        return self.call(who, "GET", f"/api/surveys/{sid}")

    def answers_body(self, who, sid, value="yes", items=None):
        """What the page would send: the round and each entry's changed_at as `who` sees them now (or as `items`)."""
        rnd = self.view(who, sid).json()["round"]
        return {
            "round": rnd["number"],
            "answers": [
                {"item_id": i["item_id"], "value": value, "changed_at": i["changed_at"]} for i in (items or rnd["items"])
            ],
        }

    def answer(self, who, sid, value="yes"):
        return self.call(who, "PUT", f"/api/surveys/{sid}/answers", json=self.answers_body(who, sid, value))

    def home(self, who):
        return self.call(who, "GET", "/api/home").json()

    def picture(self, who="Admin", color=(200, 60, 40)) -> str:
        """A generated picture in `who`'s collection (a different colour is a different picture): its id."""
        import picture_samples

        data = picture_samples.jpeg(color=color)
        r = self.call(who, "POST", "/api/pictures", files={"file": ("bild.jpg", data, "image/jpeg")})
        assert r.status_code == 201, r.text
        return r.json()["id"]

    def pictures(self, n, who="Admin") -> list[str]:
        """n different pictures in `who`'s collection."""
        return [self.picture(who, color=((10 + 37 * i) % 256, (200 - 15 * i) % 256, (7 * i) % 256)) for i in range(n)]

    def create_pictures(self, pairs, participants=("Lena",), question="Welches gefällt dir besser?", title="Ferien",
                        author="Admin"):
        """A picture survey; pairs as (picture_a, picture_b) or (picture_a, picture_b, label_a, label_b)."""
        body = {
            "title": title,
            "kind": "pictures",
            "question": question,
            "pairs": [pair_body(p) for p in pairs],
            "participants": [self.id[n] for n in participants],
        }
        r = self.call(author, "POST", "/api/surveys", json=body)
        assert r.status_code == 201, r.text
        return r.json()["id"]


def pair_body(pair) -> dict:
    a, b, *labels = pair
    label_a, label_b = labels or ("", "")
    return {"picture_a": a, "picture_b": b, "label_a": label_a, "label_b": label_b}
