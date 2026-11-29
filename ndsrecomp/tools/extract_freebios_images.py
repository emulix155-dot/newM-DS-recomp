#!/usr/bin/env python3
"""Recover the exact FreeBIOS input images from the checked-in C++ embedding.

The source repository's optional third_party/freebios gitlink is not present
in every checkout. The generated vendor/freebios/freebios_images.cpp is
tracked, and is sufficient to reconstruct the two binary inputs byte-for-byte.
"""
from __future__ import annotations

import argparse
import hashlib
import re
from pathlib import Path

IMAGES = {
    "nds_freebios9": ("drastic_bios_arm9.bin", 4096),
    "nds_freebios7": ("drastic_bios_arm7.bin", 16384),
}


def extract(source: str, symbol: str, expected_size: int) -> bytes:
    pattern = re.compile(
        rf"const\s+unsigned\s+char\s+{re.escape(symbol)}\s*"
        rf"\[\s*(\d+)\s*\]\s*=\s*\{{(.*?)\}}\s*;",
        re.DOTALL,
    )
    matches = list(pattern.finditer(source))
    if len(matches) != 1:
        raise ValueError(f"expected exactly one definition of {symbol}, found {len(matches)}")
    match = matches[0]
    declared_size = int(match.group(1))
    if declared_size != expected_size:
        raise ValueError(
            f"{symbol} declares {declared_size} bytes, expected {expected_size}"
        )
    body = match.group(2)
    tokens = re.findall(r"0x([0-9a-fA-F]{2})", body)
    residue = re.sub(r"0x[0-9a-fA-F]{2}", "", body)
    if re.sub(r"[\s,]", "", residue):
        raise ValueError(f"unexpected token in initializer for {symbol}")
    data = bytes(int(token, 16) for token in tokens)
    if len(data) != expected_size:
        raise ValueError(
            f"{symbol} contains {len(data)} byte literals, expected {expected_size}"
        )
    return data


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--source",
        type=Path,
        default=Path("ndsrecomp/vendor/freebios/freebios_images.cpp"),
        help="tracked C++ file containing the embedded FreeBIOS images",
    )
    parser.add_argument(
        "--out",
        type=Path,
        default=Path("build/freebios-inputs"),
        help="directory for reconstructed ARM9/ARM7 binary inputs",
    )
    args = parser.parse_args()

    source = args.source.read_text(encoding="utf-8")
    args.out.mkdir(parents=True, exist_ok=True)
    for symbol, (filename, expected_size) in IMAGES.items():
        data = extract(source, symbol, expected_size)
        destination = args.out / filename
        destination.write_bytes(data)
        print(
            f"{filename}: {len(data)} bytes, "
            f"SHA-256 {hashlib.sha256(data).hexdigest()}"
        )
    print(f"FreeBIOS inputs reconstructed in {args.out.resolve()}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
