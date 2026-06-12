"""Local command-backed image generation provider.

This backend lets Hermes route the existing ``image_generate`` tool to any
locally installed model runner (ComfyUI wrapper, diffusion CLI, Python script,
etc.) without adding a bespoke provider for every stack.
"""

from __future__ import annotations

import logging
import os
import shlex
import subprocess
import tempfile
import time
from pathlib import Path
from typing import Any, Dict, Optional, Tuple

from agent.image_gen_provider import (
    DEFAULT_ASPECT_RATIO,
    ImageGenProvider,
    error_response,
    resolve_aspect_ratio,
    success_response,
)
from hermes_constants import get_hermes_home

logger = logging.getLogger(__name__)

DEFAULT_PROVIDER_NAME = "default"
DEFAULT_TIMEOUT_SECONDS = 300.0
VALID_IMAGE_FORMATS = {"png", "jpg", "jpeg", "webp"}


def _load_image_config() -> Dict[str, Any]:
    try:
        from hermes_cli.config import load_config

        cfg = load_config()
    except Exception as exc:
        logger.debug("Could not load image_gen config: %s", exc)
        return {}
    section = cfg.get("image_gen") if isinstance(cfg, dict) else None
    return section if isinstance(section, dict) else {}


def _provider_section(image_config: Dict[str, Any]) -> Dict[str, Any]:
    providers = image_config.get("providers")
    return providers if isinstance(providers, dict) else {}


def _is_command_config(value: Any) -> bool:
    return (
        isinstance(value, dict)
        and str(value.get("type", "command")).strip().lower() == "command"
        and bool(str(value.get("command", "")).strip())
    )


def _selected_command_provider(image_config: Dict[str, Any]) -> Tuple[Optional[str], Optional[Dict[str, Any]]]:
    local_cfg = image_config.get("local_command")
    if not isinstance(local_cfg, dict):
        local_cfg = {}

    providers = _provider_section(image_config)
    preferred = (
        local_cfg.get("provider")
        or image_config.get("command_provider")
        or image_config.get("local_provider")
    )
    if isinstance(preferred, str) and preferred.strip():
        key = preferred.strip()
        cfg = providers.get(key)
        if _is_command_config(cfg):
            return key, cfg
        # Also allow the command config directly under image_gen.local_command.
        if key == "local_command" and _is_command_config(local_cfg):
            return key, local_cfg
        return key, None

    if _is_command_config(local_cfg):
        return "local_command", local_cfg

    for key, cfg in providers.items():
        if isinstance(key, str) and _is_command_config(cfg):
            return key, cfg
    return None, None


def _image_cache_dir() -> Path:
    path = get_hermes_home() / "cache" / "images"
    path.mkdir(parents=True, exist_ok=True)
    return path


def _output_format(config: Dict[str, Any], model_arg: Optional[str] = None) -> str:
    raw = config.get("output_format") or config.get("format") or "png"
    fmt = str(raw).strip().lower().lstrip(".")
    if fmt not in VALID_IMAGE_FORMATS:
        fmt = "png"
    return "jpg" if fmt == "jpeg" else fmt


def _default_output_path(provider_name: str, fmt: str) -> Path:
    safe = "".join(c if c.isalnum() or c in "._-" else "_" for c in provider_name) or DEFAULT_PROVIDER_NAME
    import datetime
    import uuid

    ts = datetime.datetime.now().strftime("%Y%m%d_%H%M%S")
    return _image_cache_dir() / f"local_command_{safe}_{ts}_{uuid.uuid4().hex[:8]}.{fmt}"


def _coerce_timeout(config: Dict[str, Any]) -> float:
    try:
        value = float(config.get("timeout", DEFAULT_TIMEOUT_SECONDS))
    except (TypeError, ValueError):
        return DEFAULT_TIMEOUT_SECONDS
    return max(1.0, min(value, 3600.0))


def _dimensions_for_aspect(aspect: str) -> Tuple[int, int]:
    if aspect == "portrait":
        return 768, 1344
    if aspect == "landscape":
        return 1344, 768
    return 1024, 1024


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


def _image_file_error(path: Path, fmt: str) -> Optional[str]:
    if not path.exists():
        return f"no file exists at {path}"
    try:
        data = path.read_bytes()
    except OSError as exc:
        return f"could not read {path}: {exc}"
    if not data:
        return f"file at {path} is empty"
    if fmt == "png":
        if not data.startswith(b"\x89PNG\r\n\x1a\n"):
            return "PNG signature is missing"
        if b"IEND" not in data[-64:]:
            return "PNG end marker is missing"
    elif fmt in {"jpg", "jpeg"}:
        if not (data.startswith(b"\xff\xd8") and data.endswith(b"\xff\xd9")):
            return "JPEG start/end markers are missing"
    elif fmt == "webp":
        if not (data.startswith(b"RIFF") and data[8:12] == b"WEBP"):
            return "WEBP RIFF marker is missing"
    return None


def _wait_for_complete_image(path: Path, fmt: str, timeout: float = 5.0) -> Optional[str]:
    """Wait until a generated image is stable and structurally complete."""
    deadline = time.monotonic() + timeout
    last_size = -1
    stable_count = 0
    last_error: Optional[str] = None
    while time.monotonic() < deadline:
        if path.exists():
            try:
                size = path.stat().st_size
            except OSError as exc:
                last_error = f"could not stat {path}: {exc}"
            else:
                if size > 0 and size == last_size:
                    stable_count += 1
                else:
                    stable_count = 0
                last_size = size
                last_error = _image_file_error(path, fmt)
                if stable_count >= 2 and last_error is None:
                    return None
        else:
            last_error = f"no file exists at {path}"
        time.sleep(0.1)
    return last_error or f"image at {path} did not become stable before delivery"


class LocalCommandImageGenProvider(ImageGenProvider):
    @property
    def name(self) -> str:
        return "local-command"

    @property
    def display_name(self) -> str:
        return "Local Command"

    def is_available(self) -> bool:
        _name, cfg = _selected_command_provider(_load_image_config())
        return cfg is not None

    def list_models(self):
        image_config = _load_image_config()
        name, cfg = _selected_command_provider(image_config)
        if not cfg:
            return []
        model = str(cfg.get("model") or image_config.get("model") or name or "local-command").strip()
        return [{"id": model, "display": model, "strengths": "Local command-backed image generation"}]

    def default_model(self) -> Optional[str]:
        models = self.list_models()
        return models[0]["id"] if models else None

    def get_setup_schema(self) -> Dict[str, Any]:
        return {
            "name": "Local Command",
            "badge": "local",
            "tag": "Run a configured local image-generation command/script",
            "env_vars": [],
        }

    def generate(
        self,
        prompt: str,
        aspect_ratio: str = DEFAULT_ASPECT_RATIO,
        **kwargs: Any,
    ) -> Dict[str, Any]:
        prompt = (prompt or "").strip()
        aspect = resolve_aspect_ratio(aspect_ratio)
        image_config = _load_image_config()
        provider_name, config = _selected_command_provider(image_config)

        if not prompt:
            return error_response(
                error="Prompt is required and must be a non-empty string",
                error_type="invalid_argument",
                provider=self.name,
                aspect_ratio=aspect,
            )
        if not config or not provider_name:
            return error_response(
                error=(
                    "No local command image provider configured. Set "
                    "image_gen.provider: local-command and add "
                    "image_gen.providers.<name>.type: command with a command "
                    "that writes {output_path}."
                ),
                error_type="not_configured",
                provider=self.name,
                prompt=prompt,
                aspect_ratio=aspect,
            )

        command_template = str(config.get("command") or "").strip()
        if not command_template:
            return error_response(
                error=f"image_gen.providers.{provider_name}.command is not configured",
                error_type="not_configured",
                provider=self.name,
                prompt=prompt,
                aspect_ratio=aspect,
            )

        fmt = _output_format(config)
        output = _default_output_path(provider_name, fmt)
        width, height = _dimensions_for_aspect(aspect)
        model = str(kwargs.get("model") or config.get("model") or image_config.get("model") or provider_name)
        timeout = _coerce_timeout(config)

        with tempfile.TemporaryDirectory() as tmpdir:
            prompt_path = Path(tmpdir) / "prompt.txt"
            prompt_path.write_text(prompt, encoding="utf-8")
            placeholders = {
                "prompt": prompt,
                "prompt_path": str(prompt_path),
                "output_path": str(output),
                "aspect_ratio": aspect,
                "format": fmt,
                "model": model,
                "width": str(width),
                "height": str(height),
            }
            command = _render_command(command_template, placeholders)
            try:
                completed = _run_command(command, timeout)
            except subprocess.TimeoutExpired as exc:
                return error_response(
                    error=f"Local image provider '{provider_name}' timed out after {timeout:g}s",
                    error_type="timeout",
                    provider=self.name,
                    model=model,
                    prompt=prompt,
                    aspect_ratio=aspect,
                )
            except subprocess.CalledProcessError as exc:
                detail = (exc.stderr or exc.stdout or "no command output").strip()
                return error_response(
                    error=f"Local image provider '{provider_name}' exited with code {exc.returncode}: {detail}",
                    error_type="command_failed",
                    provider=self.name,
                    model=model,
                    prompt=prompt,
                    aspect_ratio=aspect,
                )

        completion_error = _wait_for_complete_image(output, fmt)
        if completion_error:
            return error_response(
                error=f"Local image provider '{provider_name}' did not produce a complete image: {completion_error}",
                error_type="incomplete_output",
                provider=self.name,
                model=model,
                prompt=prompt,
                aspect_ratio=aspect,
            )

        return success_response(
            image=str(output),
            model=model,
            prompt=prompt,
            aspect_ratio=aspect,
            provider=self.name,
            extra={
                "command_provider": provider_name,
                "stdout": (completed.stdout or "").strip()[-2000:],
            },
        )


def register(ctx: Any) -> None:
    """Register this provider with the image-gen registry."""
    ctx.register_image_gen_provider(LocalCommandImageGenProvider())
