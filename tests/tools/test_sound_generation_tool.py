"""Tests for prompt-to-audio command generation tool."""

from __future__ import annotations

import json
import sys
from pathlib import Path

import yaml


def _write_audio_config(home: Path, command: str) -> None:
    (home / "config.yaml").write_text(
        yaml.safe_dump(
            {
                "audio_gen": {
                    "provider": "local-tone",
                    "model": "test-local-audio-model",
                    "providers": {
                        "local-tone": {
                            "type": "command",
                            "command": command,
                            "output_format": "wav",
                            "timeout": 30,
                        }
                    },
                }
            }
        ),
        encoding="utf-8",
    )


def test_sound_generate_writes_audio_file(tmp_path, monkeypatch):
    monkeypatch.setenv("HERMES_HOME", str(tmp_path))
    command = (
        f'"{sys.executable}" -c '
        '"import pathlib, sys; pathlib.Path(sys.argv[1]).write_bytes(b\'RIFFWAVE\')" '
        "{output_path}"
    )
    _write_audio_config(tmp_path, command)

    from tools.sound_generation_tool import _handle_sound_generate

    result = json.loads(
        _handle_sound_generate(
            {
                "prompt": "short bright arpeggio",
                "duration_seconds": 1,
                "output_format": "wav",
            }
        )
    )

    assert result["success"] is True
    assert result["provider"] == "local-tone"
    assert result["model"] == "test-local-audio-model"
    assert result["duration_seconds"] == 1.0
    audio = Path(result["audio"])
    assert audio.exists()
    assert audio.read_bytes() == b"RIFFWAVE"


def test_sound_generate_rejects_path_traversal(tmp_path, monkeypatch):
    monkeypatch.setenv("HERMES_HOME", str(tmp_path))
    command = f'"{sys.executable}" -c "open(__import__(\'sys\').argv[1], \'wb\').write(b\'x\')" {{output_path}}'
    _write_audio_config(tmp_path, command)

    from tools.sound_generation_tool import _handle_sound_generate

    result = json.loads(
        _handle_sound_generate(
            {
                "prompt": "bad path",
                "output_path": "../escape.wav",
            }
        )
    )

    assert result["success"] is False
    assert result["error_type"] == "invalid_argument"


def test_sound_generate_reports_missing_config(tmp_path, monkeypatch):
    monkeypatch.setenv("HERMES_HOME", str(tmp_path))
    (tmp_path / "config.yaml").write_text("audio_gen:\n  provider: missing\n", encoding="utf-8")

    from tools.sound_generation_tool import _handle_sound_generate

    result = json.loads(_handle_sound_generate({"prompt": "kick drum"}))

    assert result["success"] is False
    assert result["error_type"] == "not_configured"
