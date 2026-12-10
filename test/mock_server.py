"""Fake Plex + Tautulli for testing Media Refresh without the real servers.

Usage:  python3 test/mock_server.py <port> <request-log-file>
Run one copy on 32400 (Plex) and one on 8282 (Tautulli). Any token or API
key is accepted except "wrong", which tests the error path. Create a file
named add_kids in the working folder to make a new "Kids" library appear.

After a scan request, /library/sections reports libraries as refreshing for
MOCK_SCAN_SECS seconds (default 10), one library dropping off at a time, so
the smart wait has something to watch. Set it to 0 for "nothing to scan".
"""
import json, sys, time
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import urlparse, parse_qs

LOG = open(sys.argv[2], "a")

# Mix of int and string section_ids, like real Tautulli.
LIBS = [
    {"section_id": 1, "section_name": "Animation", "section_type": "movie"},
    {"section_id": "2", "section_name": "DC & Marvel", "section_type": "movie"},
    {"section_id": 3, "section_name": "Documentary", "section_type": "movie"},
    {"section_id": 4, "section_name": "English", "section_type": "movie"},
    {"section_id": 5, "section_name": "Foreign", "section_type": "movie"},
    {"section_id": 6, "section_name": "Tamil", "section_type": "movie"},
    {"section_id": 7, "section_name": "DocuSeries", "section_type": "show"},
    {"section_id": 8, "section_name": "Dragon Ball", "section_type": "show"},
    {"section_id": 9, "section_name": "TV Shows", "section_type": "show"},
    {"section_id": 10, "section_name": "Animated Series", "section_type": "show"},
    {"section_id": 11, "section_name": "Music", "section_type": "artist"},
]
KIDS = {"section_id": 12, "section_name": "Kids", "section_type": "movie"}
import os

SCAN_SECS = float(os.environ.get("MOCK_SCAN_SECS", "10"))
PLEX_SECTIONS = ["Movies", "TV Shows", "Music"]
scan_started = None

def scanning():
    """Libraries still 'scanning': they finish one after another."""
    if scan_started is None or SCAN_SECS <= 0:
        return []
    el = time.time() - scan_started
    return [n for i, n in enumerate(PLEX_SECTIONS)
            if el < SCAN_SECS * (i + 1) / len(PLEX_SECTIONS)]

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        global scan_started
        u = urlparse(self.path); q = parse_qs(u.query)
        LOG.write(f"{u.path} {json.dumps(q, sort_keys=True)}\n"); LOG.flush()
        if u.path == "/library/sections/all/refresh":
            ok = q.get("X-Plex-Token", [""])[0] not in ("", "wrong")
            if ok:
                scan_started = time.time()
            self.send_response(200 if ok else 401); self.end_headers(); return
        if u.path == "/library/sections":
            if self.headers.get("X-Plex-Token", "") in ("", "wrong"):
                self.send_response(401); self.end_headers(); return
            busy = scanning()
            dirs = [{"key": str(i + 1), "title": n, "refreshing": n in busy}
                    for i, n in enumerate(PLEX_SECTIONS)]
            b = json.dumps({"MediaContainer": {"size": len(dirs), "Directory": dirs}}).encode()
            self.send_response(200); self.send_header("Content-Type", "application/json")
            self.end_headers(); self.wfile.write(b); return
        if u.path == "/api/v2":
            if q.get("apikey", [""])[0] in ("", "wrong"):
                body = {"response": {"result": "error", "message": "Invalid apikey", "data": {}}}
            elif q["cmd"] == ["get_library_names"]:
                body = {"response": {"result": "success", "message": None, "data": LIBS + ([KIDS] if os.path.exists("add_kids") else [])}}
            else:
                time.sleep(0.3)
                body = {"response": {"result": "success", "message": None, "data": {}}}
            b = json.dumps(body).encode()
            self.send_response(200); self.send_header("Content-Type", "application/json")
            self.end_headers(); self.wfile.write(b); return
        self.send_response(404); self.end_headers()

HTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
