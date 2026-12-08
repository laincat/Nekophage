#!/usr/bin/env python3
"""Build and verify the Windows portable package (one 7z archive).

只发绿色版，不提供安装包: the only Windows package is a 7z archive that is
extracted and run where it stands, keeping its data folders beside the
executable. No ZIP and no setup executable are produced, so there is only one
way to get the program and only one set of files to check.
"""

import argparse
import hashlib
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent

# 7z (7-Zip, 7zz or NanaZip) writes the archive; the same binary extracts it
# again, so the check after the build uses what a user would.
SEVEN_ZIP_CANDIDATES = (
    "7z",
    "7zz",
    "7za",
    r"C:\Program Files\7-Zip\7z.exe",
    r"C:\Program Files (x86)\7-Zip\7z.exe",
)


def command(*args):
    return subprocess.check_output(args, cwd=ROOT, text=True, encoding="utf-8").strip()


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def find_7z(explicit):
    if explicit:
        path = pathlib.Path(explicit).resolve()
        if not path.is_file():
            raise SystemExit(f"7z not found at {path}")
        return str(path)
    for name in SEVEN_ZIP_CANDIDATES:
        found = shutil.which(name) or (name if pathlib.Path(name).is_file() else None)
        if found:
            return found
    raise SystemExit(
        "7z not found: install 7-Zip (or NanaZip) and put it on PATH, or pass --7z <7z.exe>"
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=pathlib.Path, default=ROOT / "build" / "releases")
    parser.add_argument("--7z", dest="seven_zip", help="7z executable; PATH and the usual install folders are searched when empty")
    args = parser.parse_args()
    if sys.platform != "win32":
        parser.error("run on Windows: the package is verified by executing its binary")
    seven_zip = find_7z(args.seven_zip)
    # A branch switch can leave go.work and corestamp.go on an older Core.
    # Reject that checkout before building or publishing any package files.
    subprocess.run(["sh", "scripts/check-core.sh"], cwd=ROOT, check=True)
    out = args.out.resolve()
    out.mkdir(parents=True, exist_ok=True)
    revision = command("git", "rev-parse", "HEAD")
    arch = command("go", "env", "GOARCH")

    with tempfile.TemporaryDirectory(prefix="nekophage-package-", dir=out) as temporary:
        work = pathlib.Path(temporary)
        stage = work / "Nekophage"
        stage.mkdir()
        exe = stage / "Nekophage.exe"
        subprocess.run(["go", "build", "-trimpath", "-o", str(exe), "."], cwd=ROOT, check=True)
        info = command(str(exe), "-version")
        version = info.splitlines()[0].split()[1]
        if f"commit {revision}" not in info:
            raise RuntimeError("the binary does not report the checked-out commit")
        (stage / "LICENSE").write_bytes((ROOT / "LICENSE").read_bytes())
        # LICENSE references the LGPL's incorporated GPL text, and
        # LGPL 4(b) requires that text to travel with the binary.
        (stage / "COPYING").write_bytes((ROOT / "COPYING").read_bytes())
        assets = ROOT / "internal" / "player" / "assets"
        for source, name in [
            ("HLS-LICENSE.txt", "HLS-LICENSE.txt"),
            ("APACHE-2.0.txt", "HLS-APACHE-2.0.txt"),
            ("NOTICE.md", "HLS-NOTICE.zh.txt"),
            ("NOTICE.en.md", "HLS-NOTICE.en.txt"),
        ]:
            (stage / name).write_bytes((assets / source).read_bytes())
        (stage / "BUILD-INFO.txt").write_text(
            info + "\n\nUnsigned portable build. Command: go build -trimpath .\n",
            encoding="utf-8",
        )
        (stage / "README.zh.txt").write_text(
            "Windows 绿色便携版:把整个 Nekophage 目录解压到可写的位置(例如 D:\\Apps\\Nekophage),运行 Nekophage.exe。\n"
            "解压即用:不提供安装包,没有安装或卸载步骤,也不写注册表。\n"
            "阅读器、播放器和网页登录需要 Microsoft Edge WebView2 运行时。\n"
            "初始不附带第三方源;在源管理选择漫画源、视频源或 Kazumi 规则,从文件/链接安装。\n"
            "视频包含本机媒体代理、HLS.js 与进度续播;具体平台与媒体格式验证见仓库状态记录。\n"
            "AI 功能连接另行安装的本机 Magpie;此包不包含 Magpie。\n\n"
            "所有资料都放在程序目录里,程序根目录只有随包文件:\n"
            "  data\\     源、插件、服务、Cookie、书架与设置\n"
            "  cache\\    可以随时删除、会重新生成的内容\n"
            "  logs\\     诊断日志\n"
            "  webview\\  阅读器与播放器的 WebView2 配置\n"
            "升级:用新版本的文件覆盖旧目录即可,这四个目录保持不动。删除整个目录即彻底移除。\n"
            "解压到可写的位置(不要放在 Program Files 这类只读目录),否则程序没有地方保存资料。\n\n"
            "这是未签名的绿色版。首次运行时 Windows 可能拦一次,点「更多信息 → 仍要运行」放行即可。\n"
            "版本、Core 和提交见 BUILD-INFO.txt;文件校验见 SHA256SUMS.txt。\n",
            encoding="utf-8",
        )
        (stage / "README.en.txt").write_text(
            "Windows portable: extract the whole Nekophage folder somewhere writable (for example D:\\Apps\\Nekophage) and run Nekophage.exe.\n"
            "Nothing is installed: there is no setup program, no install or uninstall step and no registry entry.\n"
            "The reader, player and web sign-in require Microsoft Edge WebView2 Runtime.\n"
            "No third-party sources are bundled; select comic/video/Kazumi in source management and install a file or URL.\n"
            "Video includes a local media proxy, HLS.js and persisted resume; see the repository status for platform/format evidence.\n"
            "AI connects to a separately installed local Magpie; Magpie is not included.\n\n"
            "Everything the app keeps stays in its folder, and the folder's top level holds only the shipped files:\n"
            "  data\\     sources, plugins, services, cookies, shelf and settings\n"
            "  cache\\    anything that can be deleted and rebuilt\n"
            "  logs\\     diagnostics\n"
            "  webview\\  the WebView2 profile of the reader and player\n"
            "To upgrade, copy the new files over the old folder; the four folders stay as they are. Deleting the folder removes the app completely.\n"
            "Extract to a writable place (not under Program Files), otherwise the program has nowhere to keep its data.\n\n"
            "This portable build is unsigned. Windows may stop it once on first start; allow it with More info → Run anyway.\n"
            "See BUILD-INFO.txt for versions and the commit, and SHA256SUMS.txt for file hashes.\n",
            encoding="utf-8",
        )
        files = sorted(stage.iterdir())
        (stage / "SHA256SUMS.txt").write_text(
            "".join(f"{digest(path)}  {path.name}\n" for path in files), encoding="utf-8"
        )
        name = f"Nekophage-{version}-windows-{arch}-{revision[:7]}.7z"
        archive = work / name
        # Solid archive, best compression: the executable is most of the payload
        # and nothing needs to be read back from the middle of it.
        subprocess.run(
            [seven_zip, "a", "-t7z", "-m0=lzma2", "-mx=9", "-ms=on", str(archive), "Nekophage"],
            cwd=work, check=True,
        )
        unpacked = work / "unpacked"
        subprocess.run([seven_zip, "x", "-y", str(archive), f"-o{unpacked}"], cwd=work, check=True)
        unpacked_stage = unpacked / "Nekophage"
        for line in (unpacked_stage / "SHA256SUMS.txt").read_text(encoding="utf-8").splitlines():
            expected, filename = line.split("  ", 1)
            if digest(unpacked_stage / filename) != expected:
                raise RuntimeError(f"unpacked checksum mismatch: {filename}")
        if sorted(path.name for path in unpacked_stage.iterdir()) != sorted(path.name for path in stage.iterdir()):
            raise RuntimeError("the archive holds a different set of files than the staged folder")
        if command(str(unpacked_stage / "Nekophage.exe"), "-version") != info:
            raise RuntimeError("the unpacked executable reports different build information")
        archive_hash = digest(archive)
        destination = out / name
        os.replace(archive, destination)
        # newline="\n": on Windows write_text turns \n into \r\n, and sha256sum -c
        # then reads the \r as part of the file name and cannot open the file.
        # The checksum is published next to the package, so it has to verify
        # with the stock tool on every platform.
        destination.with_suffix(".7z.sha256").write_text(
            f"{archive_hash}  {name}\n", encoding="utf-8", newline="\n"
        )
        print("PASS Windows build, 7z extraction, unpacked checksums and executable -version")
        print(f"package: {destination}")
        print(f"bytes: {destination.stat().st_size}")
        print(f"sha256: {archive_hash}")
        print(info)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
