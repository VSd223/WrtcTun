#!/usr/bin/env python3
"""
Локальный стенд для тестирования создания комнат DION (dion.vc) через авторизованный аккаунт (Cookie / Bearer JWT).
Запуск: python scripts/test_dion_account.py
Откроет веб-интерфейс на http://127.0.0.1:8787
"""
import json
import secrets
import ssl
import urllib.error
import urllib.request
import webbrowser
from http.server import BaseHTTPRequestHandler, HTTPServer

CTX = ssl.create_default_context()
CTX.check_hostname = False
CTX.verify_mode = ssl.CERT_NONE

HTML = """<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<title>DION Account Room Tester</title>
<style>
  body { font-family: Inter, system-ui, sans-serif; background:#0f1115; color:#e5e7eb; max-width:780px; margin:32px auto; padding:0 16px; }
  .card { background:#181b22; border:1px solid #2a303c; border-radius:14px; padding:18px; margin-bottom:16px; }
  h1 { font-size:20px; margin:0 0 8px; color:#60a5fa; }
  label { display:block; font-size:12px; color:#9ca3af; margin:10px 0 4px; }
  textarea, input { width:100%; box-sizing:border-box; background:#0f1115; color:#f3f4f6; border:1px solid #374151; border-radius:8px; padding:10px; font-family:monospace; font-size:12px; }
  .row { display:flex; gap:10px; margin-top:12px; flex-wrap:wrap; }
  button { background:#2563eb; color:#fff; border:none; border-radius:8px; padding:10px 16px; font-weight:600; cursor:pointer; }
  button.sec { background:#374151; }
  button:hover { opacity:0.9; }
  pre { background:#0b0d10; border:1px solid #262b36; border-radius:8px; padding:12px; overflow:auto; max-height:360px; font-size:12px; white-space:pre-wrap; }
  .hint { font-size:12px; color:#9ca3af; line-height:1.5; }
</style>
</head>
<body>
  <div class="card">
    <h1>DION — Тест создания комнат с аккаунта (Cookie / Bearer)</h1>
    <div class="hint">
      1. Откройте <a href="https://dion.vc" target="_blank" style="color:#60a5fa">https://dion.vc</a> и войдите в свой аккаунт.<br>
      2. Нажмите <b>F12 → Network</b> (или Application → Local Storage / Cookies).<br>
      3. Скопируйте заголовок <b>Authorization: Bearer ...</b> (сам токен без слова Bearer) и/или строку <b>Cookie</b>.
    </div>
    <label>Bearer Token (JWT access_token):</label>
    <textarea id="token" rows="3" placeholder="eyJhbGciOi..."></textarea>
    <label>Cookie (необязательно, если есть Bearer):</label>
    <textarea id="cookie" rows="2" placeholder="session=...; ..."></textarea>
    <label>Название / slug комнаты (необязательно, пусто = случайный):</label>
    <input id="slug" placeholder="например: myroom123 или оставить пустым">
    <div class="row">
      <button class="sec" onclick="runAction('me')">1. Проверить профиль</button>
      <button onclick="runAction('create')">2. Создать комнату и проверить TURN</button>
    </div>
  </div>
  <div class="card">
    <div style="font-size:13px;font-weight:600;margin-bottom:8px;">Результат:</div>
    <pre id="out">Ожидание запуска...</pre>
  </div>
<script>
async function runAction(action) {
  const out = document.getElementById('out');
  out.textContent = 'Выполняется запрос...';
  const res = await fetch('/api/' + action, {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({
      token: document.getElementById('token').value.trim(),
      cookie: document.getElementById('cookie').value.trim(),
      slug: document.getElementById('slug').value.trim()
    })
  });
  const data = await res.json();
  out.textContent = JSON.stringify(data, null, 2);
}
</script>
</body>
</html>
"""


def dion_req(method: str, path: str, token: str = "", cookie: str = "", body=None):
    url = "https://api.dion.vc" + path
    headers = {
        "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/147.0.0.0 Safari/537.36",
        "Accept": "application/json",
        "Origin": "https://dion.vc",
        "Referer": "https://dion.vc/",
    }
    if token:
        t = token.removeprefix("Bearer ").strip()
        headers["Authorization"] = f"Bearer {t}"
    if cookie:
        headers["Cookie"] = cookie
    raw = None
    if body is not None:
        raw = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=raw, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10, context=CTX) as r:
            txt = r.read().decode("utf-8", "replace")
            try:
                return r.status, json.loads(txt)
            except Exception:
                return r.status, txt
    except urllib.error.HTTPError as e:
        txt = e.read().decode("utf-8", "replace")
        try:
            return e.code, json.loads(txt)
        except Exception:
            return e.code, txt
    except Exception as e:
        return 0, str(e)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        pass

    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.end_headers()
        self.wfile.write(HTML.encode("utf-8"))

    def do_POST(self):
        ln = int(self.headers.get("Content-Length", "0"))
        req_data = json.loads(self.rfile.read(ln).decode("utf-8"))
        token = req_data.get("token", "")
        cookie = req_data.get("cookie", "")
        slug = req_data.get("slug", "").strip() or f"wt-{secrets.token_hex(4)}"

        if self.path == "/api/me":
            st, resp = dion_req("GET", "/platform/v1/users/me", token, cookie)
            res = {"endpoint": "/platform/v1/users/me", "status": st, "response": resp}
        elif self.path == "/api/create":
            payloads = [
                ("/conference/v1/events/temporary", {}),
                ("/conference/v1/events", {"slug": slug}),
            ]
            attempts = []
            created_slug = None
            for ep, pl in payloads:
                st, resp = dion_req("POST", ep, token, cookie, pl)
                attempts.append({"endpoint": ep, "payload": pl, "status": st, "response": resp})
                if st in (200, 201) and isinstance(resp, dict):
                    created_slug = resp.get("slug") or slug
                    break
            verify = None
            if created_slug:
                vst, vresp = dion_req("GET", f"/conference/v1/events/slug/{created_slug}", token, cookie)
                verify = {"status": vst, "url": f"https://dion.vc/event/{created_slug}", "response": vresp}
            res = {"attempts": attempts, "verify": verify}
        else:
            res = {"error": "unknown endpoint"}

        raw = json.dumps(res, ensure_ascii=False, indent=2).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.end_headers()
        self.wfile.write(raw)


if __name__ == "__main__":
    srv = HTTPServer(("127.0.0.1", 8787), Handler)
    print("DION Account Tester running at http://127.0.0.1:8787")
    webbrowser.open("http://127.0.0.1:8787")
    srv.serve_forever()
