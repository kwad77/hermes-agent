#!/usr/bin/env python3
"""Local-model-assisted procedural image renderer for Hermes smoke/use.

This is a lightweight default local command provider: it asks the local
OpenAI-compatible vLLM server for a tiny visual spec, then renders a real PNG
locally with stdlib + numpy. If the model is unavailable, it falls back to a
prompt-hash spec so the Hermes tool still has a testable local path.
"""

from __future__ import annotations

import argparse
import json
import math
import os
import re
import struct
import zlib
from pathlib import Path

import numpy as np
import requests

DEFAULT_BASE_URL = os.environ.get("HERMES_LOCAL_MODEL_BASE_URL", "http://127.0.0.1:8000/v1")
DEFAULT_MODEL = os.environ.get("HERMES_LOCAL_MODEL_NAME", "qwen3.6-35b-a3b")


def _read_prompt(path: str | None, prompt: str | None) -> str:
    if path:
        return Path(path).read_text(encoding="utf-8").strip()
    return (prompt or "").strip()


def _hex_to_rgb(value: str) -> tuple[int, int, int]:
    value = value.strip().lstrip("#")[:6]
    if len(value) != 6 or not re.fullmatch(r"[0-9a-fA-F]{6}", value):
        raise ValueError(value)
    return (int(value[0:2], 16), int(value[2:4], 16), int(value[4:6], 16))


def _fallback_spec(prompt: str) -> dict:
    h = zlib.crc32(prompt.encode("utf-8"))
    colors = []
    for shift in (0, 8, 16):
        r = 64 + ((h >> shift) & 0x7F)
        g = 64 + ((h >> ((shift + 5) % 24)) & 0x7F)
        b = 64 + ((h >> ((shift + 11) % 24)) & 0x7F)
        colors.append(f"#{r:02x}{g:02x}{b:02x}")
    return {
        "palette": colors,
        "energy": 0.45 + (h % 50) / 100,
        "rings": 4 + h % 7,
        "title": prompt[:60] or "local model image",
    }


def _ask_model(prompt: str, model: str, base_url: str) -> dict:
    try:
        response = requests.post(
            base_url.rstrip("/") + "/chat/completions",
            json={
                "model": model,
                "messages": [
                    {
                        "role": "system",
                        "content": (
                            "Return only compact JSON for a procedural abstract image: "
                            "palette (3 hex colors), energy (0.1-1.0), rings (3-10), title."
                        ),
                    },
                    {"role": "user", "content": prompt},
                ],
                "temperature": 0.6,
                "max_tokens": 160,
            },
            timeout=25,
        )
        response.raise_for_status()
        text = response.json()["choices"][0]["message"]["content"]
        match = re.search(r"\{.*\}", text, re.S)
        if not match:
            raise ValueError(text)
        spec = json.loads(match.group(0))
        if not isinstance(spec, dict):
            raise ValueError("model did not return an object")
        return spec
    except Exception:
        return _fallback_spec(prompt)


def _write_png(path: Path, rgb: np.ndarray) -> None:
    height, width, _ = rgb.shape
    raw = b"".join(b"\x00" + rgb[y].astype(np.uint8).tobytes() for y in range(height))

    def chunk(kind: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)

    png = b"\x89PNG\r\n\x1a\n"
    png += chunk("IHDR".encode(), struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
    png += chunk(b"IDAT", zlib.compress(raw, 6))
    png += chunk(b"IEND", b"")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(png)


def _render(spec: dict, width: int, height: int) -> np.ndarray:
    palette_raw = spec.get("palette") if isinstance(spec.get("palette"), list) else []
    colors = []
    for item in palette_raw[:3]:
        try:
            colors.append(np.array(_hex_to_rgb(str(item)), dtype=np.float32))
        except ValueError:
            pass
    fallback_palette = _fallback_spec(str(spec))["palette"]
    while len(colors) < 3:
        colors.append(np.array(_hex_to_rgb(str(fallback_palette[len(colors)])), dtype=np.float32))

    energy = float(spec.get("energy", 0.7) or 0.7)
    rings = int(float(spec.get("rings", 6) or 6))
    rings = max(3, min(rings, 12))

    y, x = np.mgrid[0:height, 0:width]
    nx = (x / max(width - 1, 1)) * 2 - 1
    ny = (y / max(height - 1, 1)) * 2 - 1
    r = np.sqrt(nx * nx + ny * ny)
    theta = np.arctan2(ny, nx)
    waves = (np.sin((rings * math.pi * r) + energy * 4 * np.cos(theta * 3)) + 1) / 2
    swirl = (np.sin(theta * (3 + rings % 5) + r * 8) + 1) / 2
    grad = np.clip((nx + ny + 2) / 4, 0, 1)

    img = (colors[0] * (1 - grad)[..., None] + colors[1] * grad[..., None])
    img = img * (0.55 + 0.45 * waves[..., None]) + colors[2] * (0.25 * swirl[..., None])

    # Add a central luminous disc.
    disc = np.clip(1 - r * (1.8 - min(energy, 1.0) * 0.6), 0, 1)
    img = img * (1 - disc[..., None] * 0.35) + 255 * disc[..., None] * 0.35
    return np.clip(img, 0, 255).astype(np.uint8)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--prompt-file")
    parser.add_argument("--prompt")
    parser.add_argument("--output", "--output-path", dest="output", required=True)
    parser.add_argument("--width", type=int, default=1024)
    parser.add_argument("--height", type=int, default=1024)
    parser.add_argument("--model", default=DEFAULT_MODEL)
    parser.add_argument("--base-url", default=DEFAULT_BASE_URL)
    args = parser.parse_args()

    prompt = _read_prompt(args.prompt_file, args.prompt)
    spec = _ask_model(prompt, args.model, args.base_url)
    image = _render(spec, max(64, min(args.width, 2048)), max(64, min(args.height, 2048)))
    _write_png(Path(args.output), image)
    print(json.dumps({"ok": True, "model": args.model, "spec": spec})[:1000])


if __name__ == "__main__":
    main()
