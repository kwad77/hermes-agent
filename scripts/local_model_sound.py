#!/usr/bin/env python3
"""Local-model-assisted procedural sound renderer for Hermes smoke/use.

Asks the local OpenAI-compatible model for a tiny synthesis spec, then renders a
WAV locally with Python's stdlib. If the model is unavailable, falls back to a
prompt-hash spec.
"""

from __future__ import annotations

import argparse
import json
import math
import os
import re
import struct
import wave
import zlib
from pathlib import Path

import requests

DEFAULT_BASE_URL = os.environ.get("HERMES_LOCAL_MODEL_BASE_URL", "http://127.0.0.1:8000/v1")
DEFAULT_MODEL = os.environ.get("HERMES_LOCAL_MODEL_NAME", "qwen3.6-35b-a3b")
SAMPLE_RATE = 44100


def _read_prompt(path: str | None, prompt: str | None) -> str:
    if path:
        return Path(path).read_text(encoding="utf-8").strip()
    return (prompt or "").strip()


def _fallback_spec(prompt: str) -> dict:
    h = zlib.crc32(prompt.encode("utf-8"))
    return {
        "base_frequency": 110 + (h % 660),
        "mod_frequency": 0.5 + ((h >> 8) % 50) / 10,
        "brightness": 0.25 + ((h >> 16) % 70) / 100,
        "tempo": 70 + (h % 90),
        "waveform": ["sine", "triangle", "pulse"][h % 3],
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
                            "Return only compact JSON for a procedural audio clip: "
                            "base_frequency (80-900), mod_frequency (0.2-8), "
                            "brightness (0.1-1.0), tempo (50-180), waveform "
                            "one of sine/triangle/pulse."
                        ),
                    },
                    {"role": "user", "content": prompt},
                ],
                "temperature": 0.6,
                "max_tokens": 140,
            },
            timeout=25,
        )
        response.raise_for_status()
        text = response.json()["choices"][0]["message"]["content"]
        match = re.search(r"\{.*\}", text, re.S)
        if not match:
            raise ValueError(text)
        spec = json.loads(match.group(0))
        return spec if isinstance(spec, dict) else _fallback_spec(prompt)
    except Exception:
        return _fallback_spec(prompt)


def _clamp_float(value, default: float, lo: float, hi: float) -> float:
    try:
        f = float(value)
    except (TypeError, ValueError):
        f = default
    return max(lo, min(f, hi))


def _osc(phase: float, waveform: str) -> float:
    if waveform == "triangle":
        return 2 * abs(2 * ((phase / (2 * math.pi)) % 1) - 1) - 1
    if waveform == "pulse":
        return 1.0 if math.sin(phase) >= 0 else -1.0
    return math.sin(phase)


def _render_wav(path: Path, spec: dict, duration: float) -> None:
    base = _clamp_float(spec.get("base_frequency"), 220, 80, 900)
    mod = _clamp_float(spec.get("mod_frequency"), 1.5, 0.2, 8)
    brightness = _clamp_float(spec.get("brightness"), 0.5, 0.1, 1.0)
    tempo = _clamp_float(spec.get("tempo"), 100, 50, 180)
    waveform = str(spec.get("waveform") or "sine").lower()
    if waveform not in {"sine", "triangle", "pulse"}:
        waveform = "sine"

    n = int(SAMPLE_RATE * duration)
    frames = bytearray()
    beat_hz = tempo / 60.0
    for i in range(n):
        t = i / SAMPLE_RATE
        env = min(1.0, t / 0.03) * min(1.0, max(0.0, (duration - t) / 0.12))
        lfo = 1 + 0.015 * math.sin(2 * math.pi * mod * t)
        gate = 0.55 + 0.45 * max(0, math.sin(2 * math.pi * beat_hz * t))
        phase = 2 * math.pi * base * lfo * t
        sample = _osc(phase, waveform)
        sample += 0.35 * brightness * math.sin(phase * 2.01)
        sample += 0.18 * brightness * math.sin(phase * 3.99)
        sample *= env * gate * 0.32
        frames.extend(struct.pack("<h", int(max(-1, min(1, sample)) * 32767)))

    path.parent.mkdir(parents=True, exist_ok=True)
    with wave.open(str(path), "wb") as wf:
        wf.setnchannels(1)
        wf.setsampwidth(2)
        wf.setframerate(SAMPLE_RATE)
        wf.writeframes(bytes(frames))


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--prompt-file")
    parser.add_argument("--prompt")
    parser.add_argument("--output", "--output-path", dest="output", required=True)
    parser.add_argument("--duration", "--duration-seconds", dest="duration", type=float, default=5.0)
    parser.add_argument("--format", default="wav")
    parser.add_argument("--model", default=DEFAULT_MODEL)
    parser.add_argument("--base-url", default=DEFAULT_BASE_URL)
    args = parser.parse_args()

    if args.format.lower() != "wav":
        raise SystemExit("local_model_sound.py currently renders wav only; set output_format: wav")

    prompt = _read_prompt(args.prompt_file, args.prompt)
    spec = _ask_model(prompt, args.model, args.base_url)
    _render_wav(Path(args.output), spec, max(0.25, min(args.duration, 60.0)))
    print(json.dumps({"ok": True, "model": args.model, "spec": spec})[:1000])


if __name__ == "__main__":
    main()
