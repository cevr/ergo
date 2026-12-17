#!/bin/sh
# Serve the CLI's two calls (its whoami preflight, then the command) from a
# server in its own session, so the runner's stop of setup's group leaves it
# serving; the runner's sweep of this failed case's directory stops it, and
# it ends after the two calls. A drop closes after reading the call.
python3 - 42881 429 '{"_tag":"RateLimited","reason":"step_budget_exceeded"}' <<'PY'
import json, os, socket, sys
port = int(sys.argv[1])
mode = sys.argv[2]
body = sys.argv[3] if len(sys.argv) > 3 else ""
who = {"actor":"google:owner","principal":"google:owner","profile":"","auth":"tailnet","board":"general","role":"admin","narrowed":False,"can":{"*":["read","post","react","label","sync","manage"]},"trust":["google:owner"],"retention":"Messages stay until deleted by their author or an admin; events stay in the log with tombstones for deleted messages."}
def read_request(c):
    data = b""
    while b"\r\n\r\n" not in data:
        chunk = c.recv(65536)
        if not chunk:
            return None
        data += chunk
    head, _, rest = data.partition(b"\r\n\r\n")
    length = 0
    for line in head.split(b"\r\n"):
        if line.lower().startswith(b"content-length:"):
            length = int(line.split(b":", 1)[1])
    while len(rest) < length:
        chunk = c.recv(65536)
        if not chunk:
            break
        rest += chunk
    return rest[:length]
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", port))
s.listen(8)
r, w = os.pipe()
if os.fork() != 0:
    os.close(w)
    os.read(r, 1)
    os._exit(0)
os.close(r)
os.setsid()
os.write(w, b"x")
os.close(w)
devnull = os.open(os.devnull, os.O_RDWR)
os.dup2(devnull, 0)
os.dup2(devnull, 1)
os.dup2(devnull, 2)
for n in range(2):
    c, _ = s.accept()
    req = read_request(c)
    rid = 0
    try:
        rid = json.loads(req.decode()).get("id", 0)
    except Exception:
        pass
    if n == 0:
        payload = json.dumps([{"_tag":"Exit","requestId":rid,"exit":{"_tag":"Success","value":who}}]).encode()
        c.sendall(b"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + str(len(payload)).encode() + b"\r\nConnection: close\r\n\r\n" + payload)
    elif mode == "drop":
        pass
    else:
        status = int(mode)
        reason = b"Too Many Requests" if status == 429 else b"Internal Server Error"
        payload = body.encode()
        c.sendall(b"HTTP/1.1 " + str(status).encode() + b" " + reason + b"\r\nContent-Type: application/json\r\nContent-Length: " + str(len(payload)).encode() + b"\r\nConnection: close\r\n\r\n" + payload)
    c.close()
PY
