"""Runs the model with OpenVINO, on an Intel processor or its graphics.

The image and the text parts are converted from PyTorch once and kept in the
Hugging Face cache, so later starts do not load the PyTorch weights. Texts run
on the processor, so that a search does not wait for the photos on the graphics.
"""

import os
import shutil
import tempfile
import threading
from pathlib import Path

# OpenVINO reports its use to Intel unless told not to.
os.environ["OPENVINO_TELEMETRY_OPTOUT"] = "1"

import openvino as ov  # noqa: E402
import torch  # noqa: E402
import transformers  # noqa: E402
from huggingface_hub.constants import HF_HOME  # noqa: E402
from transformers import AutoModel  # noqa: E402

from hub import cached  # noqa: E402


class _ImageTower(torch.nn.Module):
    def __init__(self, model) -> None:
        super().__init__()
        self.model = model

    def forward(self, pixel_values):
        return _tensor(self.model.get_image_features(pixel_values=pixel_values))


class _TextTower(torch.nn.Module):
    def __init__(self, model) -> None:
        super().__init__()
        self.model = model

    def forward(self, input_ids):
        return _tensor(self.model.get_text_features(input_ids=input_ids))


def _tensor(output):
    return output if isinstance(output, torch.Tensor) else output.pooler_output


def _convert(name: str, revision: str | None, directory: Path, image_size: int, text_length: int) -> None:
    model = cached(AutoModel.from_pretrained, name, revision=revision, dtype=torch.float32).eval()
    directory.parent.mkdir(parents=True, exist_ok=True)
    # Written beside and renamed, so that an interrupted start leaves no half of it.
    temporary = Path(tempfile.mkdtemp(dir=directory.parent))
    try:
        parts = (
            ("image", _ImageTower(model), torch.zeros(1, 3, image_size, image_size)),
            ("text", _TextTower(model), torch.zeros(1, text_length, dtype=torch.long)),
        )
        for part, tower, example in parts:
            with torch.no_grad():
                converted = ov.convert_model(tower, example_input=example, input=[list(example.shape)])
            # Compressed weights would give other vectors.
            ov.save_model(converted, temporary / f"{part}.xml", compress_to_fp16=False)
        temporary.rename(directory)
    finally:
        shutil.rmtree(temporary, ignore_errors=True)


class OpenVINOModel:
    """One photo or text at a time, each part behind a lock of its own."""

    def __init__(self, name: str, revision: str | None, device: str, image_size: int, text_length: int) -> None:
        core = ov.Core()
        if device not in core.available_devices:
            raise RuntimeError(f"OpenVINO finds no {device}, only {core.available_devices}")
        key = f"{name.replace('/', '--')}-{ov.__version__.split('-')[0]}-{torch.__version__.split('+')[0]}-{transformers.__version__}-{(revision or 'latest')[:12]}"
        directory = Path(HF_HOME) / "openvino" / key
        if not directory.is_dir():
            _convert(name, revision, directory, image_size, text_length)
        if device != "CPU":
            # Kept kernels make the next start on graphics quicker.
            core.set_property(device, {"CACHE_DIR": str(Path(HF_HOME) / "openvino" / "compiled")})
        # Graphics default to half precision, which gives other vectors.
        config = {"INFERENCE_PRECISION_HINT": os.environ.get("ML_OPENVINO_PRECISION", "f32")}
        self._image = core.compile_model(directory / "image.xml", device, config)
        self._text = core.compile_model(directory / "text.xml", "CPU", config)
        self._image_lock = threading.Lock()
        self._text_lock = threading.Lock()

    def image_features(self, pixel_values: torch.Tensor) -> torch.Tensor:
        """Returns the features of one photo, given as a batch of one."""
        with self._image_lock:
            return torch.from_numpy(self._image(pixel_values.numpy())[0].copy())

    def text_features(self, input_ids: torch.Tensor) -> torch.Tensor:
        with self._text_lock:
            return torch.from_numpy(self._text(input_ids.numpy())[0].copy())
