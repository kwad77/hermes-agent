"""Generic local sound/audio generation tool.

``sound_generate`` is intentionally prompt-to-audio rather than text-to-speech.
It runs a configured local command provider (MusicGen, AudioCraft, Bark/SFX,
Riffusion wrapper, or any script) and returns the audio file it writes.
"""

from __future__ import annotations

import datetime
import json
import logging
import os
import shlex
import subprocess
import tempfile
import uuid
from pathlib import Path
from typing import Any, Dict, Optional, Tuple

from hermes_constants import get_hermes_home
from tools.registry import registry

logger = logging.getLogger(__name__)

DEFAULT_PROVIDER_NAME = "default"
DEFAULT_TIMEOUT_SECONDS = 300.0
DEFAULT_DURATION_SECONDS = 5.0
VALID_AUDIO_FORMATS = {"mp3", "wav", "ogg", "opus", "flac"}


def _tool_error(message: str, error_type: str = "audio_gen_error", **extra: Any) -> str:
    payload = {"success": False, "audio": None, "error": message, "error_type": error_type}
    payload.update({k: v for k, v in extra.items() if v is not None})
    return json.dumps(payload)


def _tool_success(**payload: Any) -> str:
    data = {"success": True}
    data.update(payload)
    return json.dumps(data)


def _load_audio_config() -> Dict[str, Any]:
    try:
        from hermes_cli.config import load_config

        cfg = load_config()
    except Exception as exc:
        logger.debug("Could not load audio_gen config: %s", exc)
        return {}
    section = cfg.get("audio_gen") if isinstance(cfg, dict) else None
    return section if isinstance(section, dict) else {}


def _provider_section(audio_config: Dict[str, Any]) -> Dict[str, Any]:
    providers = audio_config.get("providers")
    return providers if isinstance(providers, dict) else {}


def _is_command_config(value: Any) -> bool:
    return (
        isinstance(value, dict)
        and str(value.get("type", "command")).strip().lower() == "command"
        and bool(str(value.get("command", "")).strip())
    )


def _selected_command_provider(audio_config: Dict[str, Any]) -> Tuple[Optional[str], Optional[Dict[str, Any]]]:
    providers = _provider_section(audio_config)
    preferred = audio_config.get("provider") or audio_config.get("command_provider")
    if isinstance(preferred, str) and preferred.strip():
        key = preferred.strip()
        cfg = providers.get(key)
        if _is_command_config(cfg):
            return key, cfg
        return key, None
    for key, cfg in providers.items():
        if isinstance(key, str) and _is_command_config(cfg):
            return key, cfg
    return None, None


def _has_command_provider() -> bool:
    _name, cfg = _selected_command_provider(_load_audio_config())
    return cfg is not None


def _audio_cache_dir() -> Path:
    path = get_hermes_home() / "cache" / "audio"
    path.mkdir(parents=True, exist_ok=True)
    return path


def _coerce_format(value: Any, fallback: str = "wav") -> str:
    fmt = str(value or fallback).strip().lower().lstrip(".")
    return fmt if fmt in VALID_AUDIO_FORMATS else fallback


def _coerce_duration(value: Any) -> float:
    try:
        duration = float(value)
    except (TypeError, ValueError):
        return DEFAULT_DURATION_SECONDS
    return max(0.25, min(duration, 600.0))


def _coerce_timeout(config: Dict[str, Any]) -> float:
    try:
        value = float(config.get("timeout", DEFAULT_TIMEOUT_SECONDS))
    except (TypeError, ValueError):
        return DEFAULT_TIMEOUT_SECONDS
    return max(1.0, min(value, 7200.0))


def _default_output_path(provider_name: str, fmt: str) -> Path:
    safe = "".join(c if c.isalnum() or c in "._-" else "_" for c in provider_name) or DEFAULT_PROVIDER_NAME
    ts = datetime.datetime.now().strftime("%Y%m%d_%H%M%S")
    return _audio_cache_dir() / f"sound_{safe}_{ts}_{uuid.uuid4().hex[:8]}.{fmt}"


def _resolve_output_path(output_path: Optional[str], provider_name: str, fmt: str) -> Path:
    if not output_path:
        return _default_output_path(provider_name, fmt)
    raw = Path(str(output_path)).expanduser()
    if ".." in raw.parts:
        raise ValueError("output_path must not contain '..' path components")
    if not raw.is_absolute():
        raw = _audio_cache_dir() / raw
    if raw.suffix.lower().lstrip(".") != fmt:
        raw = raw.with_suffix(f".{fmt}")
    raw.parent.mkdir(parents=True, exist_ok=True)
    return raw


def _render_command(template: str, placeholders: Dict[str, str]) -> str:
    rendered = template
    for key, value in placeholders.items():
        rendered = rendered.replace("{" + key + "}", shlex.quote(str(value)))
    return rendered


def _run_command(command: str, timeout: float) -> subprocess.CompletedProcess:
    return subprocess.run(
        command,
        shell=True,
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        timeout=timeout,
        check=True,
        env=os.environ.copy(),
    )


def _generate_command_audio(
    *,
    prompt: str,
    output_path: Optional[str],
    duration_seconds: Any,
    output_format: Optional[str],
) -> str:
    audio_config = _load_audio_config()
    provider_name, config = _selected_command_provider(audio_config)
    if not config or not provider_name:
        return _tool_error(
            "No command audio provider configured. Set audio_gen.provider and "
            "audio_gen.providers.<name>.type: command with a command that writes {output_path}.",
            "not_configured",
        )

    prompt = (prompt or "").strip()
    if not prompt:
        return _tool_error("prompt is required for sound generation", "invalid_argument")

    fmt = _coerce_format(output_format or config.get("output_format") or config.get("format"), "wav")
    duration = _coerce_duration(duration_seconds or config.get("duration_seconds"))
    model = str(config.get("model") or audio_config.get("model") or provider_name)
    timeout = _coerce_timeout(config)

    try:
        output = _resolve_output_path(output_path, provider_name, fmt)
    except ValueError as exc:
        return _tool_error(str(exc), "invalid_argument")
    if output.exists():
        output.unlink()

    command_template = str(config.get("command") or "").strip()
    if not command_template:
        return _tool_error(f"audio_gen.providers.{provider_name}.command is not configured", "not_configured")

    with tempfile.TemporaryDirectory() as tmpdir:
        prompt_path = Path(tmpdir) / "prompt.txt"
        prompt_path.write_text(prompt, encoding="utf-8")
        placeholders = {
            "prompt": prompt,
            "prompt_path": str(prompt_path),
            "output_path": str(output),
            "duration_seconds": f"{duration:g}",
            "duration": f"{duration:g}",
            "format": fmt,
            "model": model,
        }
        command = _render_command(command_template, placeholders)
        try:
            completed = _run_command(command, timeout)
        except subprocess.TimeoutExpired:
            return _tool_error(
                f"Audio provider '{provider_name}' timed out after {timeout:g}s",
                "timeout",
                provider=provider_name,
                model=model,
            )
        except subprocess.CalledProcessError as exc:
            detail = (exc.stderr or exc.stdout or "no command output").strip()
            return _tool_error(
                f"Audio provider '{provider_name}' exited with code {exc.returncode}: {detail}",
                "command_failed",
                provider=provider_name,
                model=model,
            )

    if not output.exists() or output.stat().st_size <= 0:
        return _tool_error(
            f"Audio provider '{provider_name}' produced no output at {output}",
            "empty_output",
            provider=provider_name,
            model=model,
        )

    return _tool_success(
        audio=str(output),
        provider=provider_name,
        model=model,
        prompt=prompt,
        duration_seconds=duration,
        output_format=fmt,
        stdout=(completed.stdout or "").strip()[-2000:],
    )


def _handle_sound_generate(args: Dict[str, Any], **_kw: Any) -> str:
    return _generate_command_audio(
        prompt=args.get("prompt", ""),
        output_path=args.get("output_path"),
        duration_seconds=args.get("duration_seconds", DEFAULT_DURATION_SECONDS),
        output_format=args.get("output_format"),
    )


registry.register(
    name="sound_generate",
    toolset="audio_gen",
    schema={
        "name": "sound_generate",
        "description": (
            "Generate music, sound effects, or other prompt-to-audio clips "
            "using the configured local audio_gen command provider. Returns "
            "a local audio file path. This is not text-to-speech; use "
            "text_to_speech for spoken narration."
        ),
        "parameters": {
            "type": "object",
            "properties": {
                "prompt": {
                    "type": "string",
                    "description": "Description of the music/sound/effect to generate.",
                },
                "duration_seconds": {
                    "type": "number",
                    "description": "Desired clip duration in seconds (provider may clamp/ignore).",
                    "default": DEFAULT_DURATION_SECONDS,
                },
                "output_format": {
                    "type": "string",
                    "enum": sorted(VALID_AUDIO_FORMATS),
                    "description": "Desired audio container/codec extension.",
                    "default": "wav",
                },
                "output_path": {
                    "type": "string",
                    "description": "Optional relative or absolute output path. Relative paths are placed under $HERMES_HOME/cache/audio/.",
                },
            },
            "required": ["prompt"],
        },
    },
    handler=_handle_sound_generate,
    check_fn=_has_command_provider,
    description="Prompt-to-audio generation via a configured local command provider",
    emoji="🎧",
)
