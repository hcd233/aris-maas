"""在临时 HOME 验证多选、确认前取消、目录换链以及预览后文件变化。"""
import fcntl
import os
from pathlib import Path
import pty
import select
import struct
import subprocess
import sys
import termios
import time


def run(action):
    home = Path.home() / action
    project = home / "project"
    project.mkdir(parents=True)
    target = project / ".agents/skills/aris-cli/SKILL.md"
    if action == "edit":
        subprocess.run([sys.argv[1], "skill", "install", "aris-cli", "-a", "codex", "-y"],
                       cwd=project, check=True)

    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 100, 0, 0))
    p = subprocess.Popen([sys.argv[1], "skill", "install", "--interactive"], cwd=project,
                         stdin=slave, stdout=slave, stderr=slave)
    os.close(slave)

    def expect(text):
        data = bytearray()
        deadline = time.monotonic() + 12
        while text not in data:
            delay = deadline - time.monotonic()
            assert delay > 0 and select.select([master], [], [], delay)[0], (text, data[-500:])
            chunk = os.read(master, 16384)
            assert chunk, (text, data[-500:])
            if b"\x1b[6n" in chunk:
                os.write(master, b"\x1b[1;1R")
            if b"\x1b]11;?" in chunk:
                os.write(master, b"\x1b]11;rgb:0000/0000/0000\x1b\\")
            data.extend(chunk)

    def send(*keys):
        for key in keys:
            os.write(master, key)
            time.sleep(0.08)

    try:
        expect(b"Select skills")
        send(b" ", b"\x1b[B", b" ", b"\r")
        expect(b"Installation scope")
        send(b"\r")
        expect(b"Select agents")
        send(b" ", b"\x1b[B", b" ", b"\r")
        expect(b"Proceed with installation?")
        if action == "terminate":
            send(b"\x1b[D")
            p.terminate()
        elif action == "cancel":
            send(b"n")
        else:
            if action == "swap":
                project.rename(home / "previous")
                (home / "outside").mkdir()
                project.symlink_to(home / "outside")
            if action == "edit":
                target.write_text("edited")
            send(b"y")
        rc = p.wait(timeout=10)
        files = list(home.rglob("SKILL.md"))
        if action == "install":
            assert rc == 0 and len(files) == 4, (action, rc, files)
        elif action == "edit":
            assert rc != 0 and files == [target] and target.read_text() == "edited", (rc, files)
        else:
            assert rc != 0 and not files, (action, rc, files)
    finally:
        if p.poll() is None:
            p.kill()
            p.wait()
        os.close(master)


for scenario in ("terminate", "cancel", "swap", "edit", "install"):
    run(scenario)
