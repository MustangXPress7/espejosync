# -*- coding: utf-8 -*-
"""E2E TLS automatizado — cobertura del 'trust E2E web manual' restante de 0.9.2.

El trust en el navegador se simula con ignoreHTTPSErrors (== aceptar el cert
autofirmado como haría el usuario manualmente). Valida:
  setup gate / login -> dashboard por HTTPS, API autenticada sobre TLS,
  tls=true en /api/network, CA descargable, regenerate, badge TLS "Activo".

Uso:
  go build -o espejosync.exe .
  python e2e/tls_trust_e2e.py

Arranca (o reutiliza) espejosync.exe con e2e/tls.config.yaml en el puerto 9092
y una DB dedicada en e2e/data-e2e/. Contraseña maestra del test: test1234.
Requiere Python >= 3.9 y `pip install playwright` + Edge/Chrome instalado.
"""
import ssl
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

from playwright.sync_api import sync_playwright

HERE = Path(__file__).parent
BASE = "https://127.0.0.1:9092"
PORT = 9092
MASTER = "test1234"
OPERATOR = "E2E Operador"

results = []


def check(name, ok, detail=""):
    results.append(ok)
    detail_safe = str(detail).encode("ascii", "replace").decode()
    print(("PASS" if ok else "FAIL"), "|", name, "|" if detail_safe else "", detail_safe[:90])


def server_alive():
    """HTTPS health check tolerando el cert autofirmado."""
    ctx = ssl.create_default_context()
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_NONE
    try:
        with urllib.request.urlopen(BASE + "/api/health", context=ctx, timeout=3) as r:
            return r.status == 200
    except Exception:
        return False


def start_server():
    if server_alive():
        return None
    proc = subprocess.Popen(
        [str(HERE.parent / "espejosync.exe"), "-config", str(HERE / "tls.config.yaml")],
        cwd=str(HERE),
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    for _ in range(30):
        if server_alive():
            return proc
        time.sleep(0.5)
    proc.terminate()
    print("FATAL: el server no levantó en 9092 con tls.config.yaml")
    sys.exit(1)


def main():
    server = start_server()
    try:
        with sync_playwright() as p:
            browser = p.chromium.launch(channel="msedge", headless=True)
            ctx = browser.new_context(ignore_https_errors=True)
            page = ctx.new_page()
            page.on("pageerror", lambda e: print("PAGEERROR:", e))

            # 1) Gate por HTTPS: setup (DB fresca) o login (DB ya configurada)
            page.goto(BASE + "/", wait_until="networkidle")
            needs_setup = page.evaluate(
                "fetch('/api/gate/status').then(r=>r.json()).then(j=>!j.configured)")
            if needs_setup:
                page.wait_for_selector("#setup-form:not([style*='display: none'])", timeout=8000)
                page.fill("#setup-password", MASTER)
                page.fill("#setup-confirm", MASTER)
                page.fill("#setup-name", OPERATOR)
                page.click("#setup-form button[type=submit]")
                page.wait_for_selector("#app-layout", timeout=25000)
                check("gate por HTTPS: setup completo y dashboard autenticado", True, "Bienvenido en /")
            else:
                page.wait_for_selector("#login-form:not([style*='display: none'])", timeout=8000)
                page.fill("#login-password", MASTER)
                page.click("#login-form button[type=submit]")
                page.wait_for_selector("#app-layout", timeout=25000)
                check("gate por HTTPS: login por HTTPS", True, "dashboard autenticado")

            # 2) API autenticada por HTTPS (cookie gate sobre TLS)
            me = page.evaluate("fetch('/api/projects').then(r=>r.status)")
            check("API autenticada por HTTPS", me == 200, f"GET /api/projects -> {me}")

            # 3) tls=true en /api/network
            net = page.evaluate("fetch('/api/network').then(r=>r.json())")
            check("config: tls=true en /api/network", net.get("tls") is True, f"tls={net.get('tls')}")

            # 4) Descarga de la CA autofirmada (endpoint del trust manual)
            ca = page.evaluate("fetch('/api/cert/ca').then(r=>r.text())")
            check("CA descargable y PEM válido", "BEGIN CERTIFICATE" in ca, f"{len(ca)} bytes")

            # 5) Regenerate: 200 y certificado rotado
            before = page.evaluate("fetch('/api/cert/ca').then(r=>r.text())")
            code = page.evaluate(
                "fetch('/api/network/tls/regenerate',{method:'POST'}).then(r=>r.status)")
            after = page.evaluate("fetch('/api/cert/ca').then(r=>r.text())")
            check("regenerate: 200 y cert rotado", code == 200 and before != after, f"HTTP {code}")

            # 6) Badge TLS en la pestaña Red (UI)
            page.click(".tab-action-btn[title='Conexion']")
            page.wait_for_selector(".tab-content[data-tab-content='conexion'].active", timeout=8000)
            page.wait_for_timeout(900)
            badge = page.text_content("#tls-badge-inline")
            check("UI: badge TLS = Activo", badge and "activo" in badge.lower(), f"badge={badge!r}")

            # 7) /api/network general accesible por HTTPS
            cfg = page.evaluate("fetch('/api/network').then(r=>r.json())")
            check("config /api/network accesible por HTTPS",
                  cfg.get("lan_ip") is not None or cfg.get("tunnel_provider") is not None, "ok")

            browser.close()
    finally:
        if server is not None:
            server.terminate()
            server.wait(timeout=5)

    print("=" * 60)
    print(f"RESULTADO: {sum(results)}/{len(results)} checks pasaron")
    sys.exit(0 if all(results) else 1)


if __name__ == "__main__":
    main()