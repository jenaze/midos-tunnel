"""Exercise primary loss and recovery on loopback using the packaged relay."""
import json
import pathlib
import secrets
import socket
import subprocess
import tempfile
import threading
import time

def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]

def respond(sock, message):
    while True:
        conn, _ = sock.accept()
        with conn:
            conn.settimeout(2)
            try:
                if conn.recv(1):
                    conn.sendall(message)
                    conn.recv(1)
            except OSError:
                pass

def expect(entry, expected):
    until = time.monotonic() + 30
    while time.monotonic() < until:
        try:
            with socket.create_connection(("127.0.0.1", entry), timeout=2) as c:
                c.sendall(b"?")
                if c.recv(1) == expected:
                    return
        except OSError:
            pass
        time.sleep(0.2)
    raise AssertionError(f"no response from route {expected!r}")

def exercise(reverse, folder):
    entry, a, b = port(), port(), port()
    processes = []
    def launch(name, config):
        path = pathlib.Path(folder) / (name + ".json")
        path.write_text(json.dumps(config))
        proc = subprocess.Popen(["dist/midos-tunnel", "-config", str(path)])
        processes.append(proc)
        return proc

    def pair(proto, address, host):
        common = dict(psk=secrets.token_hex(24), reverse=reverse, carriers=1,
                      fast_keepalive=True, insecure_tls=True)
        client = dict(common, mode="client", ports=[f"{entry}:{service}"])
        server = dict(common, mode="server", ports=[str(service)], targets=host)
        listener, dialer = (client, server) if reverse else (server, client)
        listener["listen" if proto == "tls" else "tcp_listen"] = address
        dialer["endpoints"] = [dict(transport=proto, server=address)]
        return client, server

    client, primary = pair("tls", f"127.0.0.1:{a}", "127.0.0.1")
    client["standby"], backup = pair("tcp", f"127.0.0.2:{b}", "127.0.0.2")
    try:
        active = launch("primary", primary)
        launch("standby", backup)
        launch("iran", client)
        expect(entry, b"A")
        active.terminate()
        active.wait(timeout=5)
        expect(entry, b"B")
        launch("primary", primary)
        expect(entry, b"A")
        print("PASS A -> B -> A, reverse =", reverse)
    finally:
        for proc in processes:
            if proc.poll() is None:
                proc.kill()
            proc.wait()

with tempfile.TemporaryDirectory() as folder:
    service = port()
    for address, message in [("127.0.0.1", b"A"), ("127.0.0.2", b"B")]:
        listener = socket.create_server((address, service))
        threading.Thread(target=respond, args=(listener, message), daemon=True).start()
    for reverse in (False, True):
        exercise(reverse, folder)
