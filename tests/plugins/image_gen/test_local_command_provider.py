"""Tests for local command-backed image generation provider."""

from __future__ import annotations

import json
import sys
from pathlib import Path

import yaml


def _write_config(home: Path, command: str) -> None:
    (home / "config.yaml").write_text(
        yaml.safe_dump(
            {
                "image_gen": {
                    "provider": "local-command",
                    "model": "test-local-image-model",
                    "local_command": {"provider": "local-smoke"},
                    "providers": {
                        "local-smoke": {
                            "type": "command",
                            "command": command,
                            "output_format": "png",
                            "timeout": 30,
                        }
                    },
                }
            }
        ),
        encoding="utf-8",
    )


def test_local_command_image_provider_writes_output(tmp_path, monkeypatch):
    monkeypatch.setenv("HERMES_HOME", str(tmp_path))
    command = (
        f'"{sys.executable}" -c '
        '"import base64, pathlib, sys; pathlib.Path(sys.argv[1]).write_bytes(base64.b64decode(\'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGNgYPgPAAEDAQD6t4TQAAAAAElFTkSuQmCC\'))" '
        "{output_path}"
    )
    _write_config(tmp_path, command)

    from plugins.image_gen.local_command import LocalCommandImageGenProvider

    provider = LocalCommandImageGenProvider()
    assert provider.is_available() is True

    result = provider.generate("a tiny robot", aspect_ratio="square")

    assert result["success"] is True
    assert result["provider"] == "local-command"
    assert result["command_provider"] == "local-smoke"
    assert result["model"] == "test-local-image-model"
    image = Path(result["image"])
    assert image.exists()
    assert image.read_bytes().startswith(b"\x89PNG\r\n\x1a\n")


def test_local_command_image_provider_reports_missing_config(tmp_path, monkeypatch):
    monkeypatch.setenv("HERMES_HOME", str(tmp_path))
    (tmp_path / "config.yaml").write_text("image_gen:\n  provider: local-command\n", encoding="utf-8")

    from plugins.image_gen.local_command import LocalCommandImageGenProvider

    result = LocalCommandImageGenProvider().generate("a cat")

    assert result["success"] is False
    assert result["error_type"] == "not_configured"


def test_register_wires_provider():
    from plugins.image_gen.local_command import LocalCommandImageGenProvider, register

    registered = []

    class _Ctx:
        def register_image_gen_provider(self, provider):
            registered.append(provider)

    register(_Ctx())

    assert len(registered) == 1
    assert isinstance(registered[0], LocalCommandImageGenProvider)
