#!/usr/bin/env python3
"""Dia TTS command-provider wrapper for Hermes.

Reads text from a temp file, optionally applies a local preset (seed, style
prefix, and/or voice-reference audio), generates with ``nari-labs/Dia-1.6B-0626``
through Hugging Face Transformers, and writes audio to the requested output.
"""

from __future__ import annotations

import argparse
import json
import os
import random
import re
import shutil
import subprocess
import sys
from pathlib import Path
from typing import Any, Dict, Optional

DEFAULT_MODEL = os.environ.get("HERMES_DIA_MODEL", "nari-labs/Dia-1.6B-0626")
DEFAULT_MAX_TOKENS = int(os.environ.get("HERMES_DIA_MAX_NEW_TOKENS", "768"))
DEFAULT_SAMPLE_RATE = 44100


def _read_text(path: str | None, text: str | None) -> str:
    if path:
        return Path(path).read_text(encoding="utf-8").strip()
    return (text or "").strip()


def _read_optional_text(path: str | None, text: str | None) -> str:
    if path and str(path).strip():
        return Path(path).expanduser().read_text(encoding="utf-8").strip()
    return (text or "").strip()


def _load_preset_file(path: str | None) -> tuple[Dict[str, Dict[str, Any]], Optional[str]]:
    if not path:
        return {}, None
    preset_path = Path(path).expanduser()
    if not preset_path.exists():
        return {}, None
    data = json.loads(preset_path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError(f"Preset file must contain a JSON object: {preset_path}")
    default_preset = data.get("default_preset")
    presets = data.get("presets", data)
    if not isinstance(presets, dict):
        raise ValueError(f"Preset file presets must be an object: {preset_path}")
    return {str(k): v for k, v in presets.items() if isinstance(v, dict)}, str(default_preset) if default_preset else None


def _preset_value(preset: Dict[str, Any], key: str, explicit: Any = None) -> Any:
    if explicit not in (None, ""):
        return explicit
    return preset.get(key)


def _normalize_dia_text(text: str, speaker: str, style_prefix: str = "") -> str:
    """Ensure Dia sees speaker tags; preserve user-authored tags when present."""
    compact = re.sub(r"\s+", " ", text).strip()
    prefix = re.sub(r"\s+", " ", style_prefix or "").strip()
    if prefix:
        compact = f"{prefix} {compact}".strip()
    if re.search(r"\[S[12]\]", compact):
        return compact
    tag = speaker if speaker in {"[S1]", "[S2]"} else "[S1]"
    return f"{tag} {compact}"


def _device(preferred: str) -> str:
    if preferred != "auto":
        return preferred
    try:
        import torch  # type: ignore

        if torch.cuda.is_available():
            return "cuda"
        if getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
            return "mps"
    except Exception:
        pass
    return "cpu"


def _coerce_seed(value: Any) -> Optional[int]:
    if value in (None, "", "none", "null", "random"):
        return None
    return int(value)


def _set_seed(seed: Optional[int], torch: Any) -> None:
    if seed is None:
        return
    random.seed(seed)
    try:
        import numpy as np  # type: ignore

        np.random.seed(seed % (2**32 - 1))
    except Exception:
        pass
    torch.manual_seed(seed)
    if torch.cuda.is_available():
        torch.cuda.manual_seed_all(seed)


def _load_audio_prompt(path: str | None) -> Optional[Any]:
    if not path:
        return None
    audio_path = Path(path).expanduser()
    if not audio_path.exists():
        raise FileNotFoundError(f"reference audio not found: {audio_path}")
    import soundfile as sf  # type: ignore

    audio, sample_rate = sf.read(str(audio_path), dtype="float32", always_2d=False)
    if getattr(audio, "ndim", 1) > 1:
        audio = audio.mean(axis=1)
    if int(sample_rate) != DEFAULT_SAMPLE_RATE:
        try:
            from scipy.signal import resample_poly  # type: ignore
            import math

            gcd = math.gcd(int(sample_rate), DEFAULT_SAMPLE_RATE)
            audio = resample_poly(audio, DEFAULT_SAMPLE_RATE // gcd, int(sample_rate) // gcd)
        except Exception as exc:
            raise RuntimeError(
                f"reference audio is {sample_rate} Hz; install scipy or provide 44100 Hz audio"
            ) from exc
    return audio


def _apply_wav_gain(path: Path, gain: float) -> None:
    """Apply a simple post-generation gain to reduce clipping/static."""
    if gain == 1.0:
        return
    import soundfile as sf  # type: ignore

    audio, sample_rate = sf.read(str(path), dtype="float32", always_2d=False)
    audio = audio * gain
    sf.write(str(path), audio, int(sample_rate))


def _save_with_optional_conversion(processor: Any, decoded: Any, output: Path, fmt: str, output_gain: float = 1.0) -> Path:
    """Use Dia processor output, then optionally ffmpeg-convert containers."""
    output.parent.mkdir(parents=True, exist_ok=True)
    fmt = fmt.lower().lstrip(".") or output.suffix.lower().lstrip(".") or "wav"
    wav_output = output if fmt == "wav" else output.with_suffix(".wav")
    processor.save_audio(decoded, str(wav_output))
    _apply_wav_gain(wav_output, output_gain)

    if fmt == "wav" or wav_output == output:
        return wav_output

    if shutil.which("ffmpeg"):
        cmd = ["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-i", str(wav_output), str(output)]
        subprocess.run(cmd, check=True)
        try:
            wav_output.unlink()
        except OSError:
            pass
        return output

    wav_output.replace(output)
    return output


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--text-file", "--input", "--input-path", dest="text_file")
    ap.add_argument("--text")
    ap.add_argument("--output", "--output-path", dest="output", required=True)
    ap.add_argument("--model", default=DEFAULT_MODEL)
    ap.add_argument("--voice", default="[S1]", help="Dia speaker tag when text lacks [S1]/[S2]")
    ap.add_argument("--format", default=None)
    ap.add_argument("--device", default=os.environ.get("HERMES_DIA_DEVICE", "auto"))
    ap.add_argument("--max-new-tokens", type=int, default=None)
    ap.add_argument("--seed", default=None, help="Integer generation seed for repeatable sampling")
    ap.add_argument("--style-prefix", default=None, help="Optional prompt/style prefix prepended before input text")
    ap.add_argument("--ref-audio", default=None, help="Optional 44.1kHz reference audio for voice conditioning")
    ap.add_argument("--ref-text", default=None, help="Transcript for --ref-audio")
    ap.add_argument("--ref-text-file", default=None, help="Transcript file for --ref-audio")
    ap.add_argument("--preset-file", default=None, help="JSON file containing Dia voice presets")
    ap.add_argument("--preset", default=None, help="Preset name inside --preset-file")
    ap.add_argument("--output-gain", type=float, default=None, help="Post-generation WAV gain multiplier")
    args = ap.parse_args()

    preset: Dict[str, Any] = {}
    active_preset = args.preset
    if args.preset_file:
        presets, default_preset = _load_preset_file(args.preset_file)
        active_preset = active_preset or default_preset
        if active_preset:
            preset = presets.get(active_preset, {})
            if not preset:
                raise SystemExit(f"Dia preset '{active_preset}' not found in {args.preset_file}")

    raw_text = _read_text(args.text_file, args.text)
    if not raw_text:
        raise SystemExit("text is required")

    voice = str(_preset_value(preset, "voice", args.voice) or "[S1]")
    style_prefix = str(_preset_value(preset, "style_prefix", args.style_prefix) or "")
    seed = _coerce_seed(_preset_value(preset, "seed", args.seed))
    ref_audio = _preset_value(preset, "ref_audio", args.ref_audio)
    ref_text = _read_optional_text(
        _preset_value(preset, "ref_text_file", args.ref_text_file),
        _preset_value(preset, "ref_text", args.ref_text),
    )
    max_new_tokens = int(_preset_value(preset, "max_new_tokens", args.max_new_tokens) or DEFAULT_MAX_TOKENS)
    output_gain = float(_preset_value(preset, "output_gain", args.output_gain) or 1.0)

    dia_text = _normalize_dia_text(raw_text, voice, style_prefix)
    output = Path(args.output).expanduser().resolve()
    fmt = (args.format or output.suffix.lstrip(".") or "wav").lower()

    try:
        import torch  # type: ignore
        from transformers import AutoProcessor, DiaForConditionalGeneration  # type: ignore
    except Exception as exc:
        raise SystemExit(
            "Dia dependencies are missing. Install a CUDA-capable stack, e.g. "
            "pip install 'transformers[torch]' soundfile accelerate, then retry. "
            f"Original error: {exc}"
        ) from exc

    torch_device = _device(args.device)
    if torch_device == "cpu":
        print(
            json.dumps({"warning": "Dia is intended for CUDA; CPU generation may be unsupported or very slow.", "model": args.model}),
            file=sys.stderr,
        )
    _set_seed(seed, torch)

    processor = AutoProcessor.from_pretrained(args.model)
    audio_prompt = _load_audio_prompt(str(ref_audio)) if ref_audio else None
    if audio_prompt is not None:
        if not ref_text:
            raise SystemExit("--ref-audio requires --ref-text or --ref-text-file")
        combined_text = f"{ref_text.strip()} {dia_text}".strip()
        inputs = processor(text=[combined_text], audio=audio_prompt, padding=True, return_tensors="pt").to(torch_device)
        audio_prompt_len = processor.get_audio_prompt_len(inputs["decoder_attention_mask"])
    else:
        inputs = processor(text=[dia_text], padding=True, return_tensors="pt").to(torch_device)
        audio_prompt_len = None

    model = DiaForConditionalGeneration.from_pretrained(args.model).to(torch_device)
    model.eval()

    with torch.inference_mode():
        generated = model.generate(**inputs, max_new_tokens=max(64, max_new_tokens))

    if audio_prompt_len is not None:
        decoded = processor.batch_decode(generated, audio_prompt_len=audio_prompt_len)
    else:
        decoded = processor.batch_decode(generated)
    actual_output = _save_with_optional_conversion(processor, decoded, output, fmt, output_gain)
    if not actual_output.exists() or actual_output.stat().st_size == 0:
        raise RuntimeError(f"Dia produced no audio at {actual_output}")

    print(
        json.dumps(
            {
                "status": "success",
                "backend": "dia-transformers",
                "model": args.model,
                "device": torch_device,
                "output": str(actual_output),
                "requested_format": fmt,
                "sample_rate": DEFAULT_SAMPLE_RATE,
                "seed": seed,
                "preset": active_preset,
                "output_gain": output_gain,
                "ref_audio": str(ref_audio) if ref_audio else None,
                "text": dia_text[:500],
            },
            ensure_ascii=False,
        )
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
