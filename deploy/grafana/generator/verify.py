"""Run every panel query of the provisioned dashboards against Grafana (Postgres) and Prometheus."""
import json, glob, base64, urllib.request, urllib.parse, re, sys

AUTH = "Basic " + base64.b64encode(b"admin:admin").decode()


def post(url, body, headers):
    req = urllib.request.Request(url, data=body, headers=headers, method="POST")
    try:
        with urllib.request.urlopen(req) as r:
            return json.load(r)
    except urllib.error.HTTPError as e:
        return json.load(e)


bad = 0
for path in sorted(glob.glob(sys.argv[1] + "/*.json")):
    dash = json.load(open(path))
    n = 0
    for p in dash["panels"]:
        for t in p.get("targets", []):
            n += 1
            if t["datasource"]["uid"] == "analytics-pg":
                body = json.dumps({"from": "now-30d", "to": "now", "queries": [dict(t, refId="A")]}).encode()
                res = post("http://localhost:3001/api/ds/query", body, {"Authorization": AUTH, "Content-Type": "application/json"})
                r = res.get("results", {}).get("A", {})
                if "error" in r or "results" not in res:
                    bad += 1
                    print("PG FAIL", path.split("/")[-1], p["title"], r.get("error", res)[:300] if isinstance(r.get("error", res), str) else res)
            else:
                expr = t["expr"].replace("$__rate_interval", "1m").replace("$__range", "1h").replace("$__interval", "1m")
                expr = re.sub(r'=~"\$\w+"', '=~".*"', expr)
                q = urllib.parse.urlencode({"query": expr}).encode()
                res = post("http://localhost:9091/api/v1/query", q, {"Content-Type": "application/x-www-form-urlencoded"})
                if res.get("status") != "success":
                    bad += 1
                    print("PROM FAIL", path.split("/")[-1], p["title"], res.get("error"))
    print(path.split("/")[-1], "queries:", n)
print("failures:", bad)
