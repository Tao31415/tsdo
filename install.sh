#!/bin/sh
# Install a single verified full program. An existing installation must
# perform its own lease, source and replica checks before any replacement.
set -eu
usage() {
	cat <<'HELP'
usage: install.sh [--version latest|vX.Y.Z|vX.Y.Z-rc.N] [--help]
       install.sh --manage --state-dir DIR --local-port PORT [--version TAG] [--force]
       install.sh --resume --state-dir DIR --local-port PORT [--original FILE|--refetch]
First install requires Python 3 and curl or wget. Set TSDO_INSTALL_DIR to choose a directory.
An existing verified full release handles updates itself. Stop shared services
and pause automatic startup before converting an unmanaged full installation.
Legacy lite releases are no longer published. Reinstall the full release
manually with the same state directory in a separate program location.

用法：install.sh [--version latest|vX.Y.Z|vX.Y.Z-rc.N] [--help]
首次安装需要 Python 3 及 curl 或 wget。可用 TSDO_INSTALL_DIR 指定目录。
已有的新版 full 程序自行核验更新。接管前请暂停自动启动并停止所有共用实例。
旧 lite 版不再发布，请在独立程序位置手动重装 full 版，沿用相同状态目录。
接管用 --manage，离线续办用 --resume。两者均须指定 --state-dir 和 --local-port。
仅在原件缺失或损坏时，可用 --original 指定匹配原件或 --refetch 允许从原来源重取。
HELP
}
for arg in "$@"; do
	case "$arg" in
		-h|--help) usage; exit 0 ;;
		--lite) echo "legacy lite is retired; reinstall full with the same state directory / 旧 lite 版请沿用相同状态目录重装 full 版" >&2; exit 1 ;;
	esac
done
command -v python3 >/dev/null 2>&1 || { echo 'Python 3 required / 需要 Python 3' >&2; exit 1; }
# Preserve interactive input when reading the Python source from a here-document.
exec python3 -I - "$@" 3<&0 <<'PY'
import hashlib, json, os, pathlib, platform, re, shutil, subprocess, sys, tempfile

def require(ok, message):
    if not ok:
        raise SystemExit(message)

def reject_duplicates(pairs):
    obj = dict(pairs)
    require(len(pairs) == len(obj), bad)
    return obj

def fetch(url, path, limit):
    if shutil.which("curl"):
        cmd = ["curl", "-q", "-fsSL", "--proto", "=https", "--max-time", "300",
               "--max-filesize", str(limit), url, "-o", str(path)]
    else:
        require(shutil.which("wget"), "curl or wget required / 需要 curl 或 wget")
        cmd = ["wget", "-q", "--https-only", "--timeout=60", url, "-O", str(path)]
    require(subprocess.run(cmd, stderr=subprocess.DEVNULL).returncode == 0 and
            0 < path.stat().st_size <= limit, "Download failed / 下载失败")
    return path.read_bytes()

def tag_ok(tag):
    return (isinstance(tag, str) and
            re.fullmatch(r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)(?:-rc\.[1-9][0-9]*)?", tag)
            and not tag.startswith(("v0.0.", "v0.1.")))

def descriptor(data, asset):
    found = re.findall(rb"TSDO-RELEASE-V1\[(v[0-9][^\]]{1,1023})\]END-TSDO-RELEASE", data)
    require(len(found) == 1, bad)
    fields = found[0].decode("ascii").split("|")
    require(len(fields) == 6, bad)
    tag, target, kind, variant, rev, caps = fields
    names = caps.split(",")
    require(tag_ok(tag) and target == asset and kind == ("rc" if "-rc." in tag else "stable")
            and variant == "full" and re.fullmatch("[0-9a-f]{40}", rev)
            and len(set(names)) == len(names) and all(re.fullmatch("[a-z0-9-]+", x) for x in names)
            and {"identity1", "identity2", "control1", "history1", "maintenance1", "conversion1", "generations1"} <= set(names), bad)
    if asset == programs[0]:
        require(data[:6] == b"\x7fELF\x02\x01" and data[18:20] == b"\x3e\0", bad)
    elif asset == programs[1]:
        require(data[:8] == bytes.fromhex("cffaedfe0c000001"), bad)
    else:
        offset = int.from_bytes(data[60:64], "little")
        require(data[:2] == b"MZ" and data[offset:offset+6] == b"PE\0\0\x64\x86", bad)
    return tag

bad = "Invalid release, manifest or program / 发布、清单或程序核验失败"
args_error = "Invalid or repeated option / 选项无效或重复"
programs = ["tsdo-linux-x86_64", "tsdo-macos-arm64", "tsdo-windows-x86_64.exe"]
system, machine = platform.system(), platform.machine().lower()
asset = {("Darwin", "arm64"): programs[1], ("Linux", "x86_64"): programs[0],
         ("Windows", "amd64"): programs[2], ("Windows", "x86_64"): programs[2]}.get((system, machine))
require(asset, "Unsupported platform / 不支持此平台")
args = sys.argv[1:]
options = {}
while args:
    name = args.pop(0)
    require(name not in options, args_error)
    if name in ("--force", "--manage", "--resume","--refetch"):
        options[name] = True
    else:
        require(name in ("--version", "--state-dir", "--local-port", "--original") and args and args[0], args_error)
        options[name] = args.pop(0)
version = options.get("--version", os.environ.get("TSDO_VERSION", "latest"))
if "--resume" not in options:
    require(version == "latest" or tag_ok(version), args_error)
dest = os.environ.get("TSDO_INSTALL_DIR", str(pathlib.Path.home() / ".local" / "bin"))
require(os.path.isabs(dest), args_error)
directory = pathlib.Path(dest).resolve()
binary = directory / ("tsdo.exe" if system == "Windows" else "tsdo")
side = pathlib.Path(str(binary) + ".install")
if os.path.lexists(binary):
    require(binary.is_file() and not binary.is_symlink() and binary.stat().st_size <= 512 << 20, bad)
    require("--state-dir" in options and "--local-port" in options, "Existing program needs --state-dir and --local-port / 已有程序须显式指定副本目录和端口")
    descriptor(binary.read_bytes(), asset)
    if "--resume" not in options:
        options["--version"] = version
    argv = [str(binary), "update"]
    for name, value in options.items():
        argv.append(name)
        if value is not True:
            argv.append(value)
    os.dup2(3, 0)
    os.execv(str(binary), argv)
require(not os.path.lexists(side) and set(options) <= {"--version"}, args_error)
repo = os.environ.get("TSDO_UPDATE_REPO", "Tao31415/tsdo")
require(re.fullmatch(r"[A-Za-z0-9_-][A-Za-z0-9_.-]*/[A-Za-z0-9_-][A-Za-z0-9_.-]*", repo), args_error)
print("Release source / 发布来源  " + repo, flush=True)
with tempfile.TemporaryDirectory() as tmp:
    root = pathlib.Path(tmp)
    path = "latest" if version == "latest" else "tags/" + version
    try:
        release = json.loads(fetch("https://api.github.com/repos/" + repo + "/releases/" + path,
                                   root / "release", 4 << 20), object_pairs_hook=reject_duplicates)
        tag = release["tag_name"]
        require(tag_ok(tag) and release["draft"] is False and release["prerelease"] is ("-rc." in tag)
                and (not release["prerelease"] if version == "latest" else tag == version), bad)
        base = "https://github.com/" + repo + "/releases/download/" + tag + "/"
        assets = release["assets"]
        require(sorted(x["name"] for x in assets) == sorted(programs + ["checksums.txt"]) and
                all(x["browser_download_url"] == base + x["name"] for x in assets), bad)
        manifest = root / "checksums.txt"
        lines = fetch(base + manifest.name, manifest, 1 << 20).decode("ascii").splitlines()
        sums = {}
        for line in lines:
            digest, name = line.split()
            if name.startswith("*"):
                name = name[1:]
            require(name in programs and name not in sums and re.fullmatch("[0-9a-fA-F]{64}", digest), bad)
            sums[name] = digest.lower()
        require(len(sums) == 3, bad)
        data = fetch(base + asset, root / asset, 512 << 20)
        require(hashlib.sha256(data).hexdigest() == sums[asset] and descriptor(data, asset) == tag, bad)
    except (KeyError, TypeError, ValueError, UnicodeError):
        raise SystemExit(bad)
    directory.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=directory) as stage:
        src = pathlib.Path(stage) / asset
        with src.open("xb") as f:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        src.chmod(0o755)
        os.link(src, binary)
        require(subprocess.run([str(binary), "register-install", repo, str(manifest)]).returncode == 0,
                "Registration interrupted. Keep the files for inspection. / 登记中断，请保留文件以便核查。")
print("Installed / 已安装  " + str(binary))
PY
