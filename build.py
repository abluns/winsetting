"""一键构建 WinSetting。

    python build.py               # 结束正在运行的实例 → 检查 → 用 go build 打包
    python build.py --skip-check  # 跳过 gofmt / vet / test

产物：dist\\windows-amd64\\WinSetting.exe
"""

import json
import os
import struct
import subprocess
import sys
import tempfile
import time
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parent
CONFIG = json.loads((ROOT / "mygo.json").read_text(encoding="utf-8"))
APP_NAME = CONFIG["name"]
EXE_NAME = f"{APP_NAME}.exe"
OUTPUT = ROOT / "dist" / "windows-amd64" / EXE_NAME
BUILD_TAG = "mygo_nowebview"  # 去掉 exe 里的 WebView2 加载代码
ICON_PNG = ROOT / CONFIG["icon"]
MANIFEST = ROOT / "embed.manifest"
SYSO = ROOT / "rsrc_windows_amd64.syso"
ICON_SIZES = (16, 24, 32, 48, 64, 128, 256)


def run(cmd, env):
    """跑一条命令，返回退出码，输出直接给到终端。"""
    print("> " + " ".join(cmd), flush=True)
    return subprocess.run(cmd, cwd=ROOT, env=env).returncode


def capture(cmd, env):
    """跑一条命令并拿到输出。"""
    return subprocess.run(cmd, cwd=ROOT, env=env, capture_output=True, text=True)


def kill_running():
    """结束正在运行的本程序：exe 被占用时复制或构建会失败。"""
    result = subprocess.run(
        ["taskkill", "/F", "/IM", EXE_NAME],
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    if result.returncode == 0:
        print(f"已结束正在运行的 {EXE_NAME}")


def check(env):
    """提交前的质量门禁：gofmt、go vet、go test。"""
    formatted = capture(["gofmt", "-l", "."], env)
    if formatted.stdout.strip():
        sys.exit("gofmt 需要处理这些文件：\n" + formatted.stdout)
    for cmd in (["go", "vet", "./..."], ["go", "test", "./..."]):
        if run(cmd, env) != 0:
            sys.exit(f"检查未通过：{' '.join(cmd)}")


def png_chunk(kind, data):
    """构造一个 PNG 数据块。"""
    return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)


def encode_png(width, height, pixels):
    """把 RGBA 像素编码成 PNG。"""
    raw = b"".join(b"\x00" + pixels[y * width * 4:(y + 1) * width * 4] for y in range(height))
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    return (
        b"\x89PNG\r\n\x1a\n"
        + png_chunk(b"IHDR", ihdr)
        + png_chunk(b"IDAT", zlib.compress(raw, 9))
        + png_chunk(b"IEND", b"")
    )


def decode_rgba_png(data):
    """解码 8 位非交错 RGBA PNG，返回 (宽, 高, 逐行像素)。"""
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        sys.exit("图标不是 PNG 文件")
    pos = 8
    idat = bytearray()
    width = height = 0
    while pos < len(data):
        size = struct.unpack_from(">I", data, pos)[0]
        kind = data[pos + 4:pos + 8]
        chunk = data[pos + 8:pos + 8 + size]
        pos += 12 + size
        if kind == b"IHDR":
            width, height, depth, color, comp, filt, interlace = struct.unpack(">IIBBBBB", chunk)
            if (depth, color, comp, filt, interlace) != (8, 6, 0, 0, 0):
                sys.exit("图标必须是 8 位非交错 RGBA PNG")
        elif kind == b"IDAT":
            idat.extend(chunk)
        elif kind == b"IEND":
            break
    raw = zlib.decompress(bytes(idat))
    stride = width * 4
    rows = []
    prev = bytearray(stride)
    p = 0
    for _ in range(height):
        filt = raw[p]
        p += 1
        line = bytearray(raw[p:p + stride])
        p += stride
        for i in range(stride):
            a = line[i - 4] if i >= 4 else 0
            b = prev[i]
            c = prev[i - 4] if i >= 4 else 0
            if filt == 1:
                line[i] = (line[i] + a) & 0xFF
            elif filt == 2:
                line[i] = (line[i] + b) & 0xFF
            elif filt == 3:
                line[i] = (line[i] + ((a + b) >> 1)) & 0xFF
            elif filt == 4:
                q = a + b - c
                pa, pb, pc = abs(q - a), abs(q - b), abs(q - c)
                pr = a if pa <= pb and pa <= pc else (b if pb <= pc else c)
                line[i] = (line[i] + pr) & 0xFF
            elif filt != 0:
                sys.exit(f"不支持的 PNG 行过滤器：{filt}")
        rows.append(bytes(line))
        prev = line
    return width, height, rows


def resize_rgba(rows, width, height, size):
    """预乘 alpha 的区域平均缩放，与 mygo build 一致，避免透明边缘发黑。"""
    out = bytearray()
    for y in range(size):
        y0 = y * height // size
        y1 = max(y0 + 1, (y + 1) * height // size)
        for x in range(size):
            x0 = x * width // size
            x1 = max(x0 + 1, (x + 1) * width // size)
            r = g = b = a = n = 0
            for yy in range(y0, y1):
                row = rows[yy]
                for xx in range(x0, x1):
                    i = xx * 4
                    alpha = row[i + 3]
                    r += row[i] * alpha
                    g += row[i + 1] * alpha
                    b += row[i + 2] * alpha
                    a += alpha
                    n += 1
            if a == 0:
                out.extend(b"\x00\x00\x00\x00")
            else:
                out.extend((r // a, g // a, b // a, a // n))
    return bytes(out)


def png_to_ico(data):
    """把 assets/icon.png 转成多尺寸 PNG 载荷的 ICO，与 mygo build 的图标组一致。"""
    width, height, rows = decode_rgba_png(data)
    images = [encode_png(size, size, resize_rgba(rows, width, height, size)) for size in ICON_SIZES]
    out = bytearray(struct.pack("<HHH", 0, 1, len(images)))
    offset = 6 + 16 * len(images)
    for size, png in zip(ICON_SIZES, images):
        dim = size % 256  # 256 在 ICO 目录里记为 0
        out.extend(struct.pack("<BBBBHHII", dim, dim, 0, 0, 1, 32, len(png), offset))
        offset += len(png)
    for png in images:
        out.extend(png)
    return bytes(out)


def set_group_icon_id(syso_path):
    """把 COFF 资源里的 RT_GROUP_ICON ID 改为 1，供 MyGo 的 LoadIconW(hInst, 1) 加载标题栏图标。

    rsrc 同时嵌入 manifest 与图标时会把 ID 1 分给 manifest、ID 2 分给图标组，
    导致窗口类图标加载失败；manifest 在 RT_MANIFEST 类型下仍保持 ID 1。
    """
    data = bytearray(syso_path.read_bytes())
    nsections = struct.unpack_from("<H", data, 2)[0]
    opt_size = struct.unpack_from("<H", data, 16)[0]
    raw = size = None
    for i in range(nsections):
        off = 20 + opt_size + i * 40
        if data[off:off + 8].rstrip(b"\0") == b".rsrc":
            size = struct.unpack_from("<I", data, off + 16)[0]
            raw = struct.unpack_from("<I", data, off + 20)[0]
            break
    if raw is None or size is None:
        sys.exit("rsrc 生成的资源文件缺少 .rsrc 段")

    def entries(rel):
        at = raw + (rel & 0x7FFFFFFF)
        count = sum(struct.unpack_from("<HH", data, at + 12))
        return [(struct.unpack_from("<II", data, at + 16 + 8 * j), at + 16 + 8 * j) for j in range(count)]

    for (type_id, group_off), _ in entries(0):
        if type_id != 14:  # RT_GROUP_ICON
            continue
        for _, id_field in entries(group_off):
            struct.pack_into("<I", data, id_field, 1)
        syso_path.write_bytes(data)
        return
    sys.exit("rsrc 生成的资源文件缺少 RT_GROUP_ICON")


def build(env, ico_path):
    """用 rsrc 生成图标与 manifest 资源，再用 go build 链接并注入 mygo 版本变量。"""
    rsrc = Path(os.path.expanduser("~/go/bin/rsrc.exe"))
    if not rsrc.exists():
        sys.exit("找不到 rsrc.exe，先跑 go install github.com/akavel/rsrc@latest")
    # .syso 必须放在 main 包目录里，go build 才会自动链接到 exe。
    resources = [
        str(rsrc),
        f"-manifest={MANIFEST}",
        f"-ico={ico_path}",
        "-arch=amd64",
        f"-o={SYSO}",
    ]
    if run(resources, env) != 0:
        sys.exit("rsrc 生成资源失败")
    set_group_icon_id(SYSO)

    ldflags = " ".join([
        "-s -w -H=windowsgui",
        f"-X github.com/egoist/mygo.packageName={APP_NAME}",
        f"-X github.com/egoist/mygo.packageVersion={CONFIG['version']}",
        f"-X github.com/egoist/mygo.packageIdentifier={CONFIG['identifier']}",
        "-X github.com/egoist/mygo.production=1",
    ])
    cmd = [
        "go", "build",
        "-tags=" + BUILD_TAG,
        "-trimpath",
        "-ldflags", ldflags,
        "-o", str(OUTPUT),
        ".",
    ]
    if run(cmd, env) != 0:
        sys.exit("go build 失败；没装好工具链时先跑 go mod tidy")


def main():
    # 把工作目录钉在项目根，避免任何子进程按调用者的 cwd 生成相对产物。
    os.chdir(ROOT)
    if not ICON_PNG.exists():
        sys.exit(f"缺少图标文件：{ICON_PNG}")
    if not MANIFEST.exists():
        sys.exit(f"缺少清单文件：{MANIFEST}")

    env = os.environ.copy()
    env["GOFLAGS"] = f"-tags={BUILD_TAG}"

    kill_running()
    if "--skip-check" not in sys.argv[1:]:
        check(env)

    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        ico = Path(tmp) / "icon.ico"
        ico.write_bytes(png_to_ico(ICON_PNG.read_bytes()))
        try:
            build(env, ico)
        finally:
            SYSO.unlink(missing_ok=True)

    if not OUTPUT.exists():
        sys.exit(f"没看到产物：{OUTPUT}")
    size = OUTPUT.stat().st_size / 1024 / 1024
    print(f"\n完成：{OUTPUT}（{size:.1f} MB，已注入多尺寸图标、运行时版本与 requireAdministrator manifest）")


if __name__ == "__main__":
    main()
