"""Render the real React UI with synthetic Wails bindings. No VPN or installed app."""
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import shutil
import subprocess
import tempfile
import threading

here = Path(__file__).resolve().parent
frontend = here.parents[1] / "frontend"


class Static(SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header("Content-Security-Policy", "default-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'none'")
        super().end_headers()

    def log_message(self, *args):
        pass


with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    ui = root / "frontend"
    shutil.copytree(frontend, ui, ignore=shutil.ignore_patterns("node_modules", "dist", ".vite"))
    (ui / "node_modules").symlink_to(frontend / "node_modules")
    main = ui / "src/main.tsx"
    code = main.read_text()
    assert "installDevMock()" in code and "import.meta.env.DEV &&" in code
    main.write_text(code.replace("import.meta.env.DEV &&", "").replace("installDevMock()", """
    installDevMock()
    const api = (window as any).go.backend.App
    api.GetTunnelView = async () => ({ id: 7, revision: 3, state: 'connected',
      health: 'UWDT_TEST_SNAPSHOT', stage: '', connectedAt: Date.now(), degraded: false })
    """))
    subprocess.run(["node_modules/.bin/vite", "build"], cwd=ui, check=True)
    subprocess.run(["swiftc", here / "main.swift", "-o", root / "probe"], check=True)
    handler = partial(Static, directory=str(ui / "dist"))
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        subprocess.run([root / "probe", str(server.server_port)], check=True, timeout=30)
        server.shutdown()
