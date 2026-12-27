"""A small DevTools protocol client for headless Chromium, standard library only."""
import base64
import json
import os
import socket
import struct
import subprocess
import time
import urllib.request

PORT = 9222


class Page:
    """The browser's only tab. Calling it sends a DevTools command: page("Page.enable")."""

    def __init__(self):
        # Chromium's own sandbox needs privileges the container does not have.
        subprocess.Popen(
            ["chromium-headless-shell", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
             "--hide-scrollbars", "--lang=en-US", "--user-data-dir=/tmp/profile",
             f"--remote-debugging-port={PORT}", "about:blank"],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        path = self._tab_url().split(str(PORT), 1)[1]
        self.sock = socket.create_connection(("127.0.0.1", PORT), timeout=40)
        key = base64.b64encode(os.urandom(16)).decode()
        self.sock.sendall((f"GET {path} HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nUpgrade: websocket\r\n"
                           f"Connection: Upgrade\r\nSec-WebSocket-Key: {key}\r\n"
                           "Sec-WebSocket-Version: 13\r\n\r\n").encode())
        reply = b""
        while b"\r\n\r\n" not in reply:
            reply += self._read(1)
        self.last_id = 0

    def _tab_url(self):
        for _ in range(100):
            try:
                with urllib.request.urlopen(f"http://127.0.0.1:{PORT}/json") as r:
                    return next(t for t in json.load(r) if t["type"] == "page")["webSocketDebuggerUrl"]
            except (OSError, StopIteration):
                time.sleep(0.1)
        raise SystemExit("visual: Chromium did not start within 10 s")

    def _read(self, n):
        data = b""
        while len(data) < n:
            part = self.sock.recv(n - len(data))
            if not part:
                raise SystemExit("visual: Chromium closed the connection")
            data += part
        return data

    def _receive(self):
        """Read one WebSocket message, which can have several frames."""
        data = b""
        while True:
            first, size = self._read(2)
            if size == 126:
                size = struct.unpack(">H", self._read(2))[0]
            elif size == 127:
                size = struct.unpack(">Q", self._read(8))[0]
            data += self._read(size)
            if first & 128:  # the last frame
                return json.loads(data)

    def __call__(self, method, **params):
        self.last_id += 1
        data = json.dumps({"id": self.last_id, "method": method, "params": params}).encode()
        # A client must mask its frames; an all-zero mask leaves the data as it is.
        self.sock.sendall(struct.pack(">BBH4x", 0x81, 128 | 126, len(data)) + data)
        while True:
            reply = self._receive()
            if reply.get("id") == self.last_id:  # everything else is an event
                if "error" in reply:
                    raise RuntimeError(f"{method}: {reply['error']}")
                return reply["result"]

    def js(self, expression):
        reply = self("Runtime.evaluate", expression=expression, returnByValue=True)
        if "exceptionDetails" in reply:
            raise RuntimeError(reply["exceptionDetails"])
        return reply["result"].get("value")

    def size(self, width, height):
        self("Emulation.setDeviceMetricsOverride", width=width, height=height, deviceScaleFactor=1, mobile=False)

    def shot(self, file, full):
        data = self("Page.captureScreenshot", captureBeyondViewport=full)["data"]
        with open(file, "wb") as f:
            f.write(base64.b64decode(data))
