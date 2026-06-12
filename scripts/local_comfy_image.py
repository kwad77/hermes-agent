#!/usr/bin/env python3
"""Qwen-planned ComfyUI txt2img wrapper for Hermes local-command image_gen.

The script accepts the generic Hermes local-command placeholders, asks the local
OpenAI-compatible LLM for a compact prompt plan when available, submits a small
SDXL txt2img workflow to a local ComfyUI server, downloads the resulting image,
and writes it to the requested output path.
"""

from __future__ import annotations

import argparse
import json
import os
import random
import shutil
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path
from typing import Any

DEFAULT_COMFY_URL = os.environ.get("HERMES_COMFY_URL", "http://127.0.0.1:8188")
DEFAULT_LLM_URL = os.environ.get("HERMES_LOCAL_MODEL_BASE_URL", "http://127.0.0.1:8000/v1")
DEFAULT_LLM_MODEL = os.environ.get("HERMES_LOCAL_MODEL_NAME", "qwen3.6-35b-a3b")
DEFAULT_CKPT = os.environ.get("HERMES_COMFY_CHECKPOINT", "sd_xl_base_1.0.safetensors")


def read_prompt(prompt_file: str | None, prompt: str | None) -> str:
    if prompt_file:
        return Path(prompt_file).read_text(encoding="utf-8").strip()
    return (prompt or "").strip()


def http_json(url: str, payload: dict[str, Any] | None = None, timeout: float = 30.0) -> Any:
    data = None
    headers = {"Accept": "application/json"}
    if payload is not None:
        data = json.dumps(payload).encode("utf-8")
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def ask_llm_for_plan(prompt: str, aspect_ratio: str, width: int, height: int, model: str) -> dict[str, Any]:
    """Return a compact generation plan; fall back to prompt directly."""
    payload = {
        "model": model or DEFAULT_LLM_MODEL,
        "messages": [
            {
                "role": "system",
                "content": (
                    "You are a prompt engineer for SDXL in ComfyUI. Return only JSON with keys: "
                    "positive_prompt, negative_prompt, steps, cfg, sampler_name, scheduler. "
                    "Make the positive prompt detailed but under 110 words. "
                    "Use safe SDXL-compatible values."
                ),
            },
            {
                "role": "user",
                "content": f"User prompt: {prompt}\nAspect: {aspect_ratio}\nSize: {width}x{height}",
            },
        ],
        "temperature": 0.3,
        "max_tokens": 420,
    }
    try:
        result = http_json(DEFAULT_LLM_URL.rstrip("/") + "/chat/completions", payload, timeout=25)
        text = result["choices"][0]["message"]["content"].strip()
        if text.startswith("```"):
            text = text.strip("`")
            if text.lower().startswith("json"):
                text = text[4:].strip()
        plan = json.loads(text)
        if isinstance(plan, dict) and plan.get("positive_prompt"):
            return plan
    except Exception:
        pass
    return {
        "positive_prompt": prompt,
        "negative_prompt": "low quality, blurry, distorted, malformed, watermark, text artifacts",
        "steps": 18,
        "cfg": 5.5,
        "sampler_name": "euler",
        "scheduler": "normal",
    }


def clamp_int(value: Any, lo: int, hi: int, default: int) -> int:
    try:
        return max(lo, min(hi, int(value)))
    except Exception:
        return default


def clamp_float(value: Any, lo: float, hi: float, default: float) -> float:
    try:
        return max(lo, min(hi, float(value)))
    except Exception:
        return default


def workflow(plan: dict[str, Any], width: int, height: int, ckpt: str) -> dict[str, Any]:
    seed = random.randint(0, 2**63 - 1)
    steps = clamp_int(plan.get("steps"), 4, 40, 18)
    cfg = clamp_float(plan.get("cfg"), 1.0, 12.0, 5.5)
    sampler = str(plan.get("sampler_name") or "euler")
    scheduler = str(plan.get("scheduler") or "normal")
    positive = str(plan.get("positive_prompt") or "an abstract image")
    negative = str(plan.get("negative_prompt") or "low quality, blurry, distorted, watermark")
    return {
        "3": {
            "class_type": "KSampler",
            "inputs": {
                "seed": seed,
                "steps": steps,
                "cfg": cfg,
                "sampler_name": sampler,
                "scheduler": scheduler,
                "denoise": 1.0,
                "model": ["4", 0],
                "positive": ["6", 0],
                "negative": ["7", 0],
                "latent_image": ["5", 0],
            },
        },
        "4": {"class_type": "CheckpointLoaderSimple", "inputs": {"ckpt_name": ckpt}},
        "5": {"class_type": "EmptyLatentImage", "inputs": {"width": width, "height": height, "batch_size": 1}},
        "6": {"class_type": "CLIPTextEncode", "inputs": {"text": positive, "clip": ["4", 1]}},
        "7": {"class_type": "CLIPTextEncode", "inputs": {"text": negative, "clip": ["4", 1]}},
        "8": {"class_type": "VAEDecode", "inputs": {"samples": ["3", 0], "vae": ["4", 2]}},
        "9": {"class_type": "SaveImage", "inputs": {"filename_prefix": "hermes_local", "images": ["8", 0]}},
    }


def wait_for_output(base_url: str, prompt_id: str, timeout: float) -> dict[str, Any]:
    deadline = time.monotonic() + timeout
    history_url = base_url.rstrip("/") + "/history/" + urllib.parse.quote(prompt_id)
    last = None
    while time.monotonic() < deadline:
        try:
            hist = http_json(history_url, timeout=10)
            last = hist
            item = hist.get(prompt_id) if isinstance(hist, dict) else None
            if item and item.get("outputs"):
                return item
            status = item.get("status") if isinstance(item, dict) else None
            if isinstance(status, dict) and status.get("status_str") == "error":
                raise RuntimeError(json.dumps(status)[:2000])
        except urllib.error.HTTPError as exc:
            if exc.code != 404:
                raise
        time.sleep(1.0)
    raise TimeoutError(f"Timed out waiting for ComfyUI prompt {prompt_id}; last={str(last)[:500]}")


def download_first_image(base_url: str, item: dict[str, Any], output: Path) -> dict[str, Any]:
    for node in item.get("outputs", {}).values():
        for image in node.get("images", []) if isinstance(node, dict) else []:
            filename = image.get("filename")
            if not filename:
                continue
            params = urllib.parse.urlencode(
                {
                    "filename": filename,
                    "subfolder": image.get("subfolder", ""),
                    "type": image.get("type", "output"),
                }
            )
            url = base_url.rstrip("/") + "/view?" + params
            output.parent.mkdir(parents=True, exist_ok=True)
            with urllib.request.urlopen(url, timeout=60) as resp, output.open("wb") as fh:
                shutil.copyfileobj(resp, fh)
            return image
    raise RuntimeError("ComfyUI history contained no image outputs")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--prompt-file")
    ap.add_argument("--prompt")
    ap.add_argument("--output", required=True)
    ap.add_argument("--width", type=int, default=1024)
    ap.add_argument("--height", type=int, default=1024)
    ap.add_argument("--aspect-ratio", default="square")
    ap.add_argument("--model", default=DEFAULT_LLM_MODEL)
    ap.add_argument("--comfy-url", default=DEFAULT_COMFY_URL)
    ap.add_argument("--checkpoint", default=DEFAULT_CKPT)
    ap.add_argument("--timeout", type=float, default=420.0)
    args = ap.parse_args()

    prompt = read_prompt(args.prompt_file, args.prompt)
    if not prompt:
        raise SystemExit("prompt is required")

    width = max(256, min(1536, args.width - (args.width % 8)))
    height = max(256, min(1536, args.height - (args.height % 8)))
    output = Path(args.output).expanduser().resolve()

    plan = ask_llm_for_plan(prompt, args.aspect_ratio, width, height, args.model)
    wf = workflow(plan, width, height, args.checkpoint)
    client_id = str(uuid.uuid4())
    submitted = http_json(args.comfy_url.rstrip("/") + "/prompt", {"prompt": wf, "client_id": client_id}, timeout=30)
    prompt_id = submitted["prompt_id"]
    item = wait_for_output(args.comfy_url, prompt_id, args.timeout)
    image = download_first_image(args.comfy_url, item, output)
    print(
        json.dumps(
            {
                "status": "success",
                "backend": "comfyui",
                "prompt_id": prompt_id,
                "checkpoint": args.checkpoint,
                "output": str(output),
                "comfy_image": image,
                "plan": plan,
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
