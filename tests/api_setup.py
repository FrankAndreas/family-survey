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
