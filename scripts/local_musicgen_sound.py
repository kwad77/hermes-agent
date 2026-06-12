#!/usr/bin/env python3
"""Qwen-prompted MusicGen wrapper for Hermes sound_generate.

Uses the ComfyUI workspace venv packages (torch/transformers/scipy) to run a
local MusicGen model and write WAV/FLAC/OGG/MP3 when supported by torchaudio.
WAV is the most reliable path and is the default Hermes config target.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import urllib.request
from pathlib import Path
from typing import Any

DEFAULT_LLM_URL = os.environ.get("HERMES_LOCAL_MODEL_BASE_URL", "http://127.0.0.1:8000/v1")
DEFAULT_LLM_MODEL = os.environ.get("HERMES_LOCAL_MODEL_NAME", "qwen3.6-35b-a3b")
DEFAULT_MUSICGEN_MODEL = os.environ.get("HERMES_MUSICGEN_MODEL", "facebook/musicgen-small")


def read_prompt(prompt_file: str | None, prompt: str | None) -> str:
    if prompt_file:
        return Path(prompt_file).read_text(encoding="utf-8").strip()
    return (prompt or "").strip()


def http_json(url: str, payload: dict[str, Any], timeout: float = 20.0) -> Any:
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json", "Accept": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def enhance_prompt(prompt: str, llm_model: str) -> str:
    payload = {
        "model": llm_model or DEFAULT_LLM_MODEL,
        "messages": [
            {
                "role": "system",
                "content": (
                    "Rewrite the user's request as one concise MusicGen prompt under 45 words. "
                    "Describe instruments, mood, tempo, texture, and sound design. Return plain text only."
                ),
            },
            {"role": "user", "content": prompt},
        ],
        "temperature": 0.4,
        "max_tokens": 120,
    }
    try:
        result = http_json(DEFAULT_LLM_URL.rstrip("/") + "/chat/completions", payload)
        text = result["choices"][0]["message"]["content"].strip().strip('"')
        return text[:500] or prompt
    except Exception:
        return prompt


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--prompt-file")
    ap.add_argument("--prompt")
    ap.add_argument("--output", required=True)
    ap.add_argument("--duration", "--duration-seconds", dest="duration", type=float, default=5.0)
    ap.add_argument("--format", default="wav")
    ap.add_argument("--model", default=DEFAULT_MUSICGEN_MODEL)
    ap.add_argument("--llm-model", default=DEFAULT_LLM_MODEL)
    ap.add_argument("--device", default=os.environ.get("HERMES_MUSICGEN_DEVICE", "auto"))
    args = ap.parse_args()

    prompt = read_prompt(args.prompt_file, args.prompt)
    if not prompt:
        raise SystemExit("prompt is required")

    duration = max(0.5, min(float(args.duration), 30.0))
    output = Path(args.output).expanduser().resolve()
    output.parent.mkdir(parents=True, exist_ok=True)

    # Heavy imports happen after argument validation so config mistakes fail fast.
    import torch  # type: ignore[reportMissingImports]
    from scipy.io import wavfile  # type: ignore[reportMissingImports]
    from transformers import AutoProcessor, MusicgenForConditionalGeneration  # type: ignore[reportMissingImports]

    device = args.device
    if device == "auto":
        device = "cuda" if torch.cuda.is_available() else "cpu"

    music_prompt = enhance_prompt(prompt, args.llm_model)
    processor = AutoProcessor.from_pretrained(args.model)
    model = MusicgenForConditionalGeneration.from_pretrained(args.model)
    model.to(device)

    inputs = processor(text=[music_prompt], padding=True, return_tensors="pt")
    inputs = {k: v.to(device) for k, v in inputs.items()}

    # MusicGen uses about 50 audio tokens per second.
    max_new_tokens = max(16, min(1500, int(duration * 50)))
    with torch.inference_mode():
        audio_values = model.generate(**inputs, max_new_tokens=max_new_tokens, do_sample=True, guidance_scale=3.0)

    audio = audio_values[0, 0].detach().float().cpu().numpy()
    sampling_rate = int(model.config.audio_encoder.sampling_rate)

    fmt = args.format.lower().lstrip(".")
    # Always write a real WAV first; convert containers opportunistically.
    wav_path = output if fmt == "wav" else output.with_suffix(".wav")
    wavfile.write(str(wav_path), sampling_rate, audio)

    if fmt != "wav":
        try:
            import torchaudio  # type: ignore[reportMissingImports]
            waveform = torch.from_numpy(audio).unsqueeze(0)
            torchaudio.save(str(output), waveform, sampling_rate, format=fmt)
            if wav_path != output and wav_path.exists():
                wav_path.unlink()
        except Exception:
            # Fall back to WAV bytes at requested path if the codec is unavailable.
            if output != wav_path:
                wav_path.replace(output)
            fmt = "wav"

    print(
        json.dumps(
            {
                "status": "success",
                "backend": "musicgen-transformers",
                "model": args.model,
                "device": device,
                "duration_seconds": duration,
                "sample_rate": sampling_rate,
                "output": str(output),
                "prompt": prompt,
                "music_prompt": music_prompt,
                "format": fmt,
            },
            ensure_ascii=False,
        )
    )
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:
        print(json.dumps({"status": "error", "error": str(exc)}), file=sys.stderr)
        raise
