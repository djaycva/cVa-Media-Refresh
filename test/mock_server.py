"""Fake Plex + Tautulli for testing Media Refresh without the real servers.

Usage:  python3 test/mock_server.py <port> <request-log-file>
Run one copy on 32400 (Plex) and one on 8282 (Tautulli). Any token or API
key is accepted except "wrong", which tests the error path. Create a file
named add_kids in the working folder to make a new "Kids" library appear.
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

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        u = urlparse(self.path); q = parse_qs(u.query)
        LOG.write(f"{u.path} {json.dumps(q, sort_keys=True)}\n"); LOG.flush()
        if u.path == "/library/sections/all/refresh":
            ok = q.get("X-Plex-Token", [""])[0] not in ("", "wrong")
            self.send_response(200 if ok else 401); self.end_headers(); return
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
