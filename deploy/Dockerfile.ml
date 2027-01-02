# The ML service, published as magellanica-photos-ml. Built from the repository's root:
#   docker buildx build -f deploy/Dockerfile.ml -t magellanica-photos-ml .
# amd64 runs the model with PyTorch or, set by ML_OPENVINO, with OpenVINO on an Intel processor
# or its graphics. arm64 runs PyTorch. Neither carries CUDA.
FROM ghcr.io/astral-sh/uv:0.14.0 AS uv

FROM python:3.13-slim-trixie
ARG TARGETARCH
WORKDIR /app
# Intel's graphics runtime, the versions of the transcoder's Intel image (deploy/Dockerfile):
# change them there and here together. The compiler's packages carry the notices of what it
# includes, not its own license.
COPY deploy/licenses/intel-graphics-compiler.txt /usr/share/doc/magellanica-photos/third-party/
ARG COMPUTE_RUNTIME=26.40.40196.8
ARG GMMLIB=22.10.2
ARG IGC=2.42.6+23070
RUN [ "$TARGETARCH" = amd64 ] || exit 0; set -e; \
    apt-get update; \
    apt-get install --yes --no-install-recommends ca-certificates curl; \
    mkdir /tmp/intel; cd /tmp/intel; \
    cr="https://github.com/intel/compute-runtime/releases/download/${COMPUTE_RUNTIME}"; \
    igc="https://github.com/intel/intel-graphics-compiler/releases/download/v${IGC%+*}"; \
    curl -fsSLO "$cr/intel-opencl-icd_${COMPUTE_RUNTIME}-0_amd64.deb"; \
    curl -fsSLO "$cr/libigdgmm12_${GMMLIB}_amd64.deb"; \
    curl -fsSLO "$igc/intel-igc-core-2_${IGC}_amd64.deb"; \
    curl -fsSLO "$igc/intel-igc-opencl-2_${IGC}_amd64.deb"; \
    printf '%s  %s\n' \
        96046069e94680b761df6e83ddc64244721178b826e3e1f8af3ca104cfd0c7c2 "intel-opencl-icd_${COMPUTE_RUNTIME}-0_amd64.deb" \
        053fceadb84a1d2f9a30a0d1bc9b16424b3f1a90cc49900fcd80aadcf25c8a4d "libigdgmm12_${GMMLIB}_amd64.deb" \
        e20539632f2d99875d8f8b225d5da58b31f98baa54bb47c6328aa98ec473ab9d "intel-igc-core-2_${IGC}_amd64.deb" \
        7f5593cf828503ffb8450967768bde9209e22753bc576296e846b5a751011fa3 "intel-igc-opencl-2_${IGC}_amd64.deb" \
        | sha256sum -c -; \
    apt-get install --yes --no-install-recommends ocl-icd-libopencl1 ./*.deb; \
    apt-get purge --yes --auto-remove curl; \
    cd /; rm -rf /tmp/intel /var/lib/apt/lists/*
# The versions of uv.lock, except that torch is the CPU build of the same version and the
# CUDA packages are left out. Each package keeps its license beside it, but for tokenizers and
# kernels of Hugging Face, which carry none: the same license is copied from transformers.
COPY ml/pyproject.toml ml/uv.lock ./
RUN --mount=from=uv,source=/uv,target=/usr/local/bin/uv set -e; \
    extras="--extra faces"; \
    [ "$TARGETARCH" != amd64 ] || extras="$extras --extra openvino"; \
    uv export --frozen --no-hashes --no-emit-project $extras > all.txt; \
    torch=$(sed -nE 's/^torch==([0-9.]+).*/\1/p' all.txt | head -1); \
    grep -vE '^(torch|nvidia-|cuda-|triton)|^\s*#' all.txt > rest.txt; \
    uv pip install --system --no-cache --index-url https://download.pytorch.org/whl/cpu "torch==$torch+cpu"; \
    uv pip install --system --no-cache -r rest.txt; \
    rm all.txt rest.txt; \
    cp /usr/local/lib/python3.13/site-packages/transformers-*.dist-info/licenses/LICENSE \
        /usr/share/doc/magellanica-photos/third-party/apache-2.0.txt; \
    mkdir /cache; chown 568:568 /cache
COPY LICENSE NOTICE.md /usr/share/doc/magellanica-photos/
COPY ml/*.py ./
# The models are downloaded into /cache at the first start.
ENV HF_HOME=/cache HOME=/tmp PYTHONDONTWRITEBYTECODE=1 HF_HUB_DISABLE_TELEMETRY=1
USER 568:568
EXPOSE 8090
# The service answers only once the models are loaded, which takes long the first time.
HEALTHCHECK --start-period=30m --start-interval=10s --interval=30s --timeout=10s \
    CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8090/healthz', timeout=8)"]
CMD ["uvicorn", "server:app", "--host", "0.0.0.0", "--port", "8090"]
