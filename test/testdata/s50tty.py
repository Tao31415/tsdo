"""Run only from the isolated S50 test. Never print terminal output."""
import fcntl
import os
import pty
import re
import select
import struct
import subprocess
import sys
import termios
import time

phase, lang, submission, *command = sys.argv[1:]
stage = "launch"


def label(en, zh):
    return zh if lang == "zh" else en


def wait_for(name, value, keys=b""):
    global stage
    stage = name
    if keys:
        os.write(master, keys)
    raw = bytearray()
    deadline = time.monotonic() + 7
    while time.monotonic() < deadline:
        if not select.select([master], [], [], 0.1)[0]:
            continue
        buf = os.read(master, 65536)
        if not buf:
            break
        raw.extend(buf)
        text = re.sub(rb"\x1b\[[0-?]*[ -/]*[@-~]", b"", raw).decode("utf-8", "replace")
        if value in text:
            return
    raise RuntimeError(name)


def cli(*args, answer=b""):
    global stage
    stage = "cli-" + args[0]
    return subprocess.run(command + list(args), input=answer, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, check=True, timeout=8).stdout.decode()


def run():
    if phase == "tty-protected":
        wait_for("readonly", label("Offline, read-only", "离网只读"))
        wait_for("deleted", "removed", b"b")
        wait_for("detail", label("Read only", "离网只读"), b"\r")
        # Following r with y would confirm restoration on a writable replica.
        wait_for("protected-return", "removed", b"ry\x1b")
        return
    wait_for("inbox", label("Inbox", "收件箱"))
    if phase == "tty-limits":
        wait_for("add", "Ctrl+N", b"a")
        wait_for("notes-file", label("UTF-8 file", "UTF-8 文件"), b"size\x0e")
        wait_for("bad-utf8", label("Select a readable", "请选择可读取"), b"invalid.txt\r")
        preview = label('Notes "&&&&', '备注 "&&&&')
        wait_for("large-preview", preview, b"large.txt\r")
        wait_for("large-refused", "1 MiB", b"\r")
        # Nothing was sent. Correct just the file in the original draft.
        wait_for("correct-file", label("UTF-8 file", "UTF-8 文件"), b"\x0e")
        wait_for("exact-preview", preview, b"exact.txt\r")
        wait_for("exact-saved", label("b history", "b 提交历史"), b"\r")
        return
    wait_for("history", label("h submissions", "h 提交历史"), b"b")
    if phase == "tty-shared":
        wait_for("local", label("Possibly sent", "可能已发出"), b"p")
        wait_for("muted", label("No entries", "暂无记录"), b"m")
        if submission in cli("pending") or submission not in cli("pending", "--all"):
            raise RuntimeError("cross-process mute")
        wait_for("include-muted", submission, b"a")
        wait_for("end", label("remaining steps", "结束全部"), b"e")
        out = cli("pending", "--all")
        action = re.findall(r"(?m)^([a-f0-9]{32}) ", out)[-1]
        cli("pending", "forget", action, answer=b"y\n")
        wait_for("stale-end", label("Binding or progress changed", "绑定或进度已变化"), b"y")
    elif phase == "tty-retired":
        wait_for("qualified", label("Full submission ID", "完整提交 ID"), b"/")
        wait_for("retired", label("Retired generation", "永久只读"), submission.encode()+b"\r")
        wait_for("retry-denied", label("Binding or progress changed", "绑定或进度已变化"), b"eyr")
    elif phase == "tty-retry":
        wait_for("lookup", label("Full submission ID", "完整提交 ID"), b"/")
        wait_for("refusal", label("Step not executed", "本步未执行"), submission.encode()+b"\r")
        wait_for("date", label("Due date", "截止日期"), b"r")
        wait_for("notes", label("Notes", "备注"), b"2090-01-01T08:00:00.000+08:00\r")
        wait_for("file", label("UTF-8 file", "UTF-8 文件"), b"\x06")
        wait_for("priority", label("Priority", "优先级"), b"notes.txt\r")
        wait_for("title", label("Title", "标题"), b"0\r")
        wait_for("review", label("verified original input", "按核对后的原输入"), b"resume-example\r")
        wait_for("success", "v2", b"y")
    else:
        raise RuntimeError("unknown phase")


def close():
    # Drain the PTY until the terminal restores its modes and exits.
    deadline = time.monotonic() + 4
    try:
        os.write(master, b"\x03")
        while proc.poll() is None and time.monotonic() < deadline:
            if select.select([master], [], [], 0.1)[0] and not os.read(master, 65536):
                break
    except OSError:
        pass
    try:
        proc.wait(timeout=2)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()
    os.close(master)


try:
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 140, 0, 0))
    proc = subprocess.Popen(command + ["tui"], env=dict(os.environ, TERM="xterm-256color"),
                            stdin=slave, stdout=slave, stderr=slave)
    os.close(slave)
    try:
        run()
    finally:
        close()
    stage = "exit"
    if proc.returncode:
        raise RuntimeError("exit")
except Exception:
    print(stage)
    sys.exit(1)
