"""Stateless ML service of Magellanica Photos.

It turns photos and search texts into vectors and keeps nothing: the
application stores the vectors and checks permissions. See the "Machine
learning" section of docs/architecture.md.
"""

import asyncio
import io
import hmac
import os
import threading
from contextlib import contextmanager

import torch
from fastapi import Depends, FastAPI, Header, HTTPException, Request, UploadFile
from PIL import Image
from pydantic import BaseModel
from transformers import AutoModel, AutoProcessor

from faces import DIMENSIONS as FACE_DIMENSIONS, IMAGE_FORMATS, MAX_IMAGE_PIXELS, MAX_UPLOAD_BYTES, FaceInference, InvalidPreview
from hub import cached

MODEL_NAME = os.environ.get("ML_MODEL", "google/siglip2-base-patch16-384")
# Change it whenever the preprocessing below changes, so that the application
# does not mix vectors made in different ways.
PREPROCESSING_VERSION = 1
MODEL_ID = f"{MODEL_NAME}@{PREPROCESSING_VERSION}"
# The commit of the model's repository on Hugging Face, so that every
# installation loads the same weights: a newer commit under the same name could
# give other vectors. Another model takes its commit from ML_MODEL_REVISION,
# or the latest one without it.
REVISIONS = {
    "google/siglip2-base-patch16-384": "f775b65a79762255128c981547af89addcfe0f88",
}
REVISION = os.environ.get("ML_MODEL_REVISION") or REVISIONS.get(MODEL_NAME)
TOKEN = os.environ.get("ML_TOKEN", "")
face_inference = FaceInference.from_environment(TOKEN)
face_request = asyncio.Lock()
# The least cosine similarity between a search text and a photo for the photo
# to count as a match. Absolute similarities differ between models, so each
# needs its own. Calibrated on Russian queries against a home library on
# 2026-11-10: matches came down to 0.068 and unrelated photos up to 0.072, so
# no value separates them. 0.070 keeps nearly all matches and lets a few
# unrelated photos in at the end of the list. Without a value for the model,
# search returns the nearest photos.
MIN_SIMILARITY = {
    "google/siglip2-base-patch16-384": 0.070,
}
min_similarity_setting = os.environ.get("ML_MIN_SIMILARITY")
MIN_SIMILARITY_FOR_MODEL = (
    float(min_similarity_setting) if min_similarity_setting else MIN_SIMILARITY.get(MODEL_NAME)
)
MAX_BATCH = 64
# SigLIP 2 was trained on lowercase text padded to 64 tokens.
TEXT_LENGTH = 64


def pick_device() -> str:
    if torch.cuda.is_available():
        return "cuda"
    if torch.backends.mps.is_available():
        return "mps"
    return "cpu"


# CPU or GPU runs the model with OpenVINO instead of PyTorch.
OPENVINO_DEVICE = os.environ.get("ML_OPENVINO", "").upper()
processor = cached(AutoProcessor.from_pretrained, MODEL_NAME, revision=REVISION)
if OPENVINO_DEVICE:
    from openvino_model import OpenVINOModel

    DEVICE = "cpu"  # where the tensors are
    DEVICE_NAME = f"openvino:{OPENVINO_DEVICE.lower()}"
    openvino_model = OpenVINOModel(MODEL_NAME, REVISION, OPENVINO_DEVICE, processor.image_processor.size["height"], TEXT_LENGTH)
else:
    DEVICE = DEVICE_NAME = pick_device()
    openvino_model = None
    # float32 everywhere, so that vectors match across devices.
    model = cached(AutoModel.from_pretrained, MODEL_NAME, revision=REVISION, dtype=torch.float32).to(DEVICE).eval()
# On the CPU photos go through the model one at a time, so that a search waits
# for one photo and not for the whole batch.
# OpenVINO takes one photo at a time on any device.
IMAGE_CHUNK = 1 if DEVICE == "cpu" else MAX_BATCH


class ModelLock:
    """One model on one device: one run at a time, texts before photos."""

    def __init__(self) -> None:
        self._changed = threading.Condition()
        self._busy = False
        self._texts = 0

    @contextmanager
    def text(self):
        with self._changed:
            self._texts += 1
            self._changed.wait_for(lambda: not self._busy)
            self._texts -= 1
            self._busy = True
        with self._release():
            yield

    @contextmanager
    def photos(self):
        with self._changed:
            self._changed.wait_for(lambda: not self._busy and not self._texts)
            self._busy = True
        with self._release():
            yield

    @contextmanager
    def _release(self):
        try:
            yield
        finally:
            with self._changed:
                self._busy = False
                self._changed.notify_all()


lock = ModelLock()

app = FastAPI(title="Magellanica Photos ML")


async def check_token(authorization: str = Header(default="")) -> None:
    # In constant time, and as bytes: compare_digest refuses text that is not ASCII.
    if TOKEN and not hmac.compare_digest(authorization.encode(), f"Bearer {TOKEN}".encode()):
        raise HTTPException(status_code=401, detail="invalid token")


def normalized(features: torch.Tensor) -> list[list[float]]:
    features = torch.nn.functional.normalize(features.float(), dim=-1)
    return features.cpu().tolist()


def as_tensor(output) -> torch.Tensor:
    # Newer transformers return a model output instead of a bare tensor.
    if isinstance(output, torch.Tensor):
        return output
    return output.pooler_output


def text_features(text: str) -> torch.Tensor:
    inputs = processor(
        text=[text], padding="max_length", max_length=TEXT_LENGTH, truncation=True, return_tensors="pt"
    ).to(DEVICE)
    if openvino_model is not None:
        return openvino_model.text_features(inputs["input_ids"])
    with lock.text(), torch.inference_mode():
        return as_tensor(model.get_text_features(**inputs))


DIMENSIONS = text_features("photo").shape[-1]


@app.get("/health", dependencies=[Depends(check_token)])
async def health() -> dict:
    status = {"model": MODEL_ID, "dimensions": DIMENSIONS, "device": DEVICE_NAME, "minSimilarity": MIN_SIMILARITY_FOR_MODEL}
    if REVISION:
        status["revision"] = REVISION
    if face_inference is not None:
        status["faces"] = {
            "model": face_inference.model,
            "dimensions": FACE_DIMENSIONS,
            "retryFloor": face_inference.retry_floor,
            # The application needs score and retry on every face.
            "scores": True,
        }
    return status


@app.get("/healthz")
async def healthz() -> dict:
    """For a container's health check, which has no token: says only that the models are loaded."""
    return {"status": "ok"}


@app.post("/faces", dependencies=[Depends(check_token)])
async def detect_faces(request: Request) -> dict:
    if face_inference is None:
        raise HTTPException(status_code=404, detail="face inference is disabled")
    async with face_request:
        preview = bytearray()
        async for chunk in request.stream():
            if len(preview) + len(chunk) > MAX_UPLOAD_BYTES:
                raise HTTPException(status_code=413, detail="preview is too large")
            preview.extend(chunk)
        try:
            faces = await asyncio.to_thread(face_inference.analyze, preview)
        except InvalidPreview as error:
            raise HTTPException(status_code=422, detail=str(error)) from error
    return {"model": face_inference.model, "faces": faces}


class TextRequest(BaseModel):
    text: str


@app.post("/embed/text", dependencies=[Depends(check_token)])
def embed_text(request: TextRequest) -> dict:
    text = request.text.strip().lower()
    if not text:
        raise HTTPException(status_code=400, detail="empty text")
    return {
        "model": MODEL_ID,
        "embedding": normalized(text_features(text))[0],
        "minSimilarity": MIN_SIMILARITY_FOR_MODEL,
    }


@app.post("/embed/image", dependencies=[Depends(check_token)])
def embed_image(images: list[UploadFile]) -> dict:
    """Returns one result per image, in order: an embedding or an error.

    A file that cannot be decoded fails alone, so the application can skip it
    and keep the rest of the batch.
    """
    if len(images) > MAX_BATCH:
        raise HTTPException(status_code=400, detail=f"at most {MAX_BATCH} images")
    results: list[dict] = [{} for _ in images]
    decoded: list[Image.Image] = []
    positions: list[int] = []
    for i, upload in enumerate(images):
        try:
            data = upload.file.read(MAX_UPLOAD_BYTES + 1)
            if len(data) > MAX_UPLOAD_BYTES:
                raise ValueError("the file is too large")
            # Opening reads only the header, so the size is checked before decoding.
            image = Image.open(io.BytesIO(data), formats=IMAGE_FORMATS)
            if image.width * image.height > MAX_IMAGE_PIXELS:
                raise ValueError("the picture has too many pixels")
            decoded.append(image.convert("RGB"))
            positions.append(i)
        except Exception as error:  # noqa: BLE001 - any decoding failure is reported per image
            results[i] = {"error": f"decode: {error}"}
    for start in range(0, len(decoded), IMAGE_CHUNK):
        inputs = processor(images=decoded[start : start + IMAGE_CHUNK], return_tensors="pt").to(DEVICE)
        if openvino_model is not None:
            features = openvino_model.image_features(inputs["pixel_values"])
        else:
            with lock.photos(), torch.inference_mode():
                features = as_tensor(model.get_image_features(**inputs))
        for position, embedding in zip(positions[start : start + IMAGE_CHUNK], normalized(features)):
            results[position] = {"embedding": embedding}
    return {"model": MODEL_ID, "results": results}
