#!/usr/bin/env python3
"""生成占位应用图标（纯标准库 PNG 写入）。"""

import os
import struct
import sys
import zlib

BG = (62, 107, 94, 255)
FG = (245, 242, 234, 255)


def inside(x: float, y: float, x0: float, y0: float, x1: float, y1: float) -> bool:
    return x0 <= x <= x1 and y0 <= y <= y1


def make_png(size: int) -> bytes:
    rows = []
    for y in range(size):
        row = bytearray([0])
        for x in range(size):
            nx = x / (size - 1)
            ny = y / (size - 1)
            color = BG
            if inside(nx, ny, 0.16, 0.20, 0.84, 0.33):
                color = FG
            elif inside(nx, ny, 0.40, 0.14, 0.60, 0.20):
                color = FG
            elif inside(nx, ny, 0.19, 0.36, 0.81, 0.82):
                color = FG
            elif inside(nx, ny, 0.36, 0.50, 0.64, 0.62):
                color = BG
            row.extend(color)
        rows.append(bytes(row))
    raw = b"".join(rows)

    def chunk(tag: bytes, data: bytes) -> bytes:
        return (
            struct.pack(">I", len(data))
            + tag
            + data
            + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)
        )

    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", ihdr)
        + chunk(b"IDAT", zlib.compress(raw, 9))
        + chunk(b"IEND", b"")
    )


def main() -> None:
    if len(sys.argv) < 2:
        print("用法: gen-icons.py <deploy/fnos 目录>", file=sys.stderr)
        sys.exit(1)
    root = sys.argv[1]
    targets = [
        (os.path.join(root, "ICON.PNG"), 64),
        (os.path.join(root, "ICON_256.PNG"), 256),
        (os.path.join(root, "app", "ui", "images", "icon_64.png"), 64),
        (os.path.join(root, "app", "ui", "images", "icon_256.png"), 256),
    ]
    for path, size in targets:
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as fh:
            fh.write(make_png(size))
        print(f"生成 {path} ({size}x{size})")


if __name__ == "__main__":
    main()
