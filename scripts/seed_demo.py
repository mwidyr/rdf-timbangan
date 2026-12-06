#!/usr/bin/env python3
"""Fill a running dev stack with about a month of demo transactions, through the real API.

Going through the API (not SQL) means netto, shift, duration, audit logs, and stock all come from
the same server code as real data. Demo data only: do not run against the production server.

    python3 scripts/seed_demo.py [--api http://localhost:8080/api] [--days 31] [--seed 7]
"""
import argparse
import json
import random
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone

WIB = timezone(timedelta(hours=7))


class Api:
    def __init__(self, base):
        self.base, self.token = base, None

    def call(self, method, path, body=None):
        req = urllib.request.Request(self.base + path, method=method, data=json.dumps(body).encode() if body is not None else None)
        req.add_header("Content-Type", "application/json")
        if self.token:
            req.add_header("Authorization", "Bearer " + self.token)
        try:
            with urllib.request.urlopen(req) as r:
                return json.loads(r.read() or "null")
        except urllib.error.HTTPError as e:
            raise RuntimeError(f"{method} {path} -> {e.code} {e.read().decode()[:200]}")


def plate(rnd):
    return f"B {rnd.randint(1000, 9999)} {''.join(rnd.choices('ABCDEFGHJKLMNPRSTUXYZ', k=3))}"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--api", default="http://localhost:8080/api")
    ap.add_argument("--username", default="admin")
    ap.add_argument("--password", default="admin-dev-password")
    ap.add_argument("--allow-remote", action="store_true", help="permit a non-localhost --api (never the production server)")
    ap.add_argument("--days", type=int, default=31)
    ap.add_argument("--seed", type=int, default=7)
    a = ap.parse_args()
    rnd = random.Random(a.seed)
    if not a.allow_remote and not any(h in a.api for h in ("localhost", "127.0.0.1")):
        raise SystemExit("Refusing to seed a non-local API. Demo data must never reach the production server.")

    api = Api(a.api)
    api.token = api.call("POST", "/auth/login", {"username": a.username, "password": a.password})["token"]
    if api.call("GET", "/receipts/?page_size=1").get("total", 0) > 0:
        raise SystemExit("Database already has receipts; run `docker compose down -v` first for a clean demo.")

    def master(kind):
        return {m["name"]: m["id"] for m in api.call("GET", f"/master/{kind}/")}

    cat_in, cat_out = master("receipt-categories"), master("output-categories")
    regions, locs = master("regions"), master("locations")
    vehicles, drivers, lines = master("vehicle-types"), master("drivers"), master("production-lines")
    origins = api.call("GET", "/master/origins/")
    kecamatan = [o for o in origins if o["kind"] == "kecamatan" and o.get("region_id")]
    tps = [o for o in origins if o["kind"] == "tps3r"]
    storage = [locs["GUDANG LAMA"], locs["GUDANG BARU"]]
    offtakers = [locs["PT. INDOCEMENT TUNGGAL PRAKARSA"], locs["PT. SOLUSI BANGUN INDONESIA"]]
    operators = ["Slamet", "Budi", "Rina", "Hendra", "Yusuf"]

    now = datetime.now(WIB)
    today = now.date()

    def when(day):
        """A time_in on `day`, spread over the three shifts; never later than an hour ago today."""
        hour = rnd.choices(range(24), weights=[2] * 8 + [5] * 8 + [3] * 8)[0]
        t = datetime(day.year, day.month, day.day, hour, rnd.randrange(60), tzinfo=WIB)
        if t > now - timedelta(hours=1):
            t = now - timedelta(hours=1, minutes=rnd.randrange(300))
        return t

    def post(path, body):
        api.call("POST", path, body)

    counts = {"receipt": 0, "production": 0, "delivery": 0}
    for i in range(a.days):
        day = today - timedelta(days=a.days - 1 - i)
        weekend = day.weekday() == 6
        is_today = day == today  # today stops an hour ago, so keep it balanced: receipts first, little output
        for _ in range(3 if is_today else (rnd.randint(1, 2) if weekend else rnd.randint(2, 3))):
            t = when(day)
            gross = rnd.randint(15500, 19500)
            fresh = True if is_today else rnd.random() < 0.7
            body = {
                "category_id": cat_in["Fresh Waste" if fresh else "TPS 3R"],
                "vehicle_type_id": rnd.choice(list(vehicles.values())),
                "plate_no": plate(rnd), "door_no": str(rnd.randint(100, 999)),
                "time_in": t.isoformat(), "time_out": (t + timedelta(minutes=rnd.randint(18, 45))).isoformat(),
                "weight_in_kg": gross, "weight_out_kg": rnd.randint(7200, 8800),
                "location_id": locs["BUNKER MSW"], "operator_in": rnd.choice(operators), "operator_out": rnd.choice(operators),
            }
            if fresh:
                o = rnd.choice(kecamatan)
                body.update(origin_id=o["id"], region_id=o["region_id"])
            else:
                body["origin_id"] = rnd.choice(tps)["id"]
            post("/receipts/", body)
            counts["receipt"] += 1

        for _ in range(1 if is_today else (rnd.randint(0, 2) if weekend else rnd.randint(1, 2))):
            t = when(day)
            lfw = rnd.random() < 0.3
            post("/outputs/", {
                "category_id": cat_out["RDF LFW" if lfw else "RDF MSW"], "plate_no": plate(rnd), "driver_id": rnd.choice(list(drivers.values())),
                "location_id": rnd.choice(storage), "line_id": rnd.choice(list(lines.values())),
                "time_in": t.isoformat(), "time_out": (t + timedelta(minutes=rnd.randint(15, 35))).isoformat(),
                "weight_in_kg": rnd.randint(21000, 26000), "weight_out_kg": rnd.randint(9000, 12000),
                "operator_in": rnd.choice(operators), "operator_out": rnd.choice(operators),
            })
            counts["production"] += 1

        if not weekend and not is_today and rnd.random() < 0.55:
            t = when(day)
            lfw = rnd.random() < 0.3
            post("/outputs/", {
                "category_id": cat_out["RDF LFW" if lfw else "RDF MSW"], "plate_no": plate(rnd), "driver_id": rnd.choice(list(drivers.values())),
                "location_id": rnd.choice(offtakers), "receipt_no": f"SJ-{day:%y%m%d}-{rnd.randint(1, 999):03d}",
                "shipper_name": rnd.choice(["PT. Mitra Angkut", "CV. Sinar Logistik", "PT. Bumi Transport"]),
                "time_in": t.isoformat(), "time_out": (t + timedelta(minutes=rnd.randint(20, 50))).isoformat(),
                "weight_in_kg": rnd.randint(28000, 36000), "weight_out_kg": rnd.randint(11000, 14000),
                "operator_in": rnd.choice(operators), "operator_out": rnd.choice(operators),
            })
            counts["delivery"] += 1

    # Monthly targets so Monitoring shows achievement instead of "belum diatur".
    for m in sorted({(today - timedelta(days=d)).strftime("%Y-%m") for d in range(a.days)}):
        api.call("PUT", f"/targets/{m}", {
            "waste_in_kg": 600000, "rdf_produced_kg": 250000, "rdf_delivered_kg": 200000, "operating_days": 26,
            "daily_rdf_msw_kg": 9000, "daily_rdf_lfw_kg": 4000, "daily_trips": 8, "daily_vehicles": 5, "efficiency_pct": 40,
        })

    # One account per role for demoing permissions; ignore "already exists".
    for username, name, role in [("pengawas", "Pengawas Demo", "plant_manager"), ("spv", "SPV Demo", "plant_head"),
                                 ("anggota", "Anggota Demo", "weighing_admin"), ("pelihat", "Pelihat Demo", "viewer")]:
        try:
            api.call("POST", "/users/", {"username": username, "full_name": name, "role": role, "password": "demo-password-1"})
        except RuntimeError as e:
            print("skip user", username, "-", str(e)[:80])

    print("Seeded:", counts, "total", sum(counts.values()))


if __name__ == "__main__":
    main()
