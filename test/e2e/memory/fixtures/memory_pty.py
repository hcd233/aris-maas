"""Run the real CLI with a controlling terminal, keeping JSON output separate."""
import os
import pty
import re
import select
import signal
import sys
import time

out = os.dup(1)
pid, tty = pty.fork()
if pid == 0:
    os.dup2(out, 1)
    os.dup2(out, 2)
    os.execv(sys.argv[1], sys.argv[1:])
os.close(out)
deadline = time.monotonic() + 15
preview = b""
while True:
    if not select.select([tty], [], [], max(0, deadline - time.monotonic()))[0]:
        os.kill(pid, signal.SIGKILL)
        break
    try:
        chunk = os.read(tty, 4096)
    except OSError:
        break
    if not chunk:
        break
    preview += chunk
    if "--interactive" in sys.argv and (b"Title: " in preview or "名称：".encode() in preview):
        os.write(tty, b"test\nprivate\nlocal draft\n.\nyes\nmore\n")
        preview = b""
    match = re.search(rb"\[([0-9a-f]{6})\]", preview)
    if "--interactive" not in sys.argv and match:
        prefix = (sys.argv[4] + " ").encode() if sys.argv[2:4] == ["project", "delete"] else b""
        os.write(tty, prefix + match.group(1) + b"\n")
        preview = b""
os.close(tty)
sys.exit(os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]))
