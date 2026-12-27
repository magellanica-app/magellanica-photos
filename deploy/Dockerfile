# Build context is the repository root.

FROM node:24-slim AS frontend
RUN npm install --global pnpm@12
WORKDIR /src/frontend
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY deploy/licenses-js.mjs /tmp/
RUN node /tmp/licenses-js.mjs /licenses/javascript.txt
COPY frontend/ ./
# Shown beside the link to the source. Declared this late so that a new commit keeps the
# dependency layer cached.
ARG VERSION=dev
RUN VERSION="$VERSION" pnpm build

# ffmpeg source and the configure options both builds share: reading MP4
# and MOV, decoding a frame, tone mapping HDR with zscale and writing a PNG,
# and repackaging a video into MOV without its metadata.
# Debian's ffmpeg package would add about 360 MB of libraries the
# application never loads. ffmpeg and ffprobe share the libraries in
# /opt/ffmpeg/lib instead of carrying a copy each. Debian's fixes never reach this build, so the
# version follows ffmpeg's own releases: change it with the checksum, and look at
# https://ffmpeg.org/security.html for the branch.
FROM debian:trixie-slim AS ffmpeg-source
ARG FFMPEG_VERSION=8.1.4
ARG FFMPEG_SHA256=8155bdaf6640bfcec206d543a152832d1737a225eb64edf7d9e4f912f0f04bac
RUN apt-get update \
    && apt-get install --yes --no-install-recommends \
        build-essential ca-certificates curl nasm pkg-config xz-utils \
        libdav1d-dev libzimg-dev zlib1g-dev \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
# Run after make install: what only a build against the libraries needs.
ENV FFMPEG_TRIM="rm -r /opt/ffmpeg/include /opt/ffmpeg/share /opt/ffmpeg/lib/pkgconfig"
RUN curl -fsSLo ffmpeg.tar.xz "https://ffmpeg.org/releases/ffmpeg-${FFMPEG_VERSION}.tar.xz" \
    && echo "${FFMPEG_SHA256}  ffmpeg.tar.xz" | sha256sum -c - \
    && tar -xJf ffmpeg.tar.xz --strip-components=1 \
    && rm ffmpeg.tar.xz
# The images built from this source carry its license, the LGPL, and say where it came from.
RUN mkdir /licenses && cp COPYING.LGPLv2.1 LICENSE.md /licenses/ \
    && printf '%s\n' \
        "FFmpeg ${FFMPEG_VERSION}, used unmodified, under the GNU LGPL 2.1 or later." \
        "Source: https://ffmpeg.org/releases/ffmpeg-${FFMPEG_VERSION}.tar.xz" \
        "SHA-256: ${FFMPEG_SHA256}" \
        "The options it was configured with are in the output of: ffmpeg -version" \
        > /licenses/SOURCE.txt
ENV FFMPEG_OPTIONS="--prefix=/opt/ffmpeg \
    --enable-shared --disable-static \
    --extra-ldexeflags=-Wl,--enable-new-dtags,-rpath,/opt/ffmpeg/lib \
    --disable-everything --disable-autodetect --disable-doc --disable-debug \
    --disable-ffplay --disable-avdevice --disable-network \
    --enable-zlib --enable-libzimg --enable-libdav1d \
    --enable-protocol=file,pipe \
    --enable-demuxer=mov,avi,matroska,mpegts \
    --enable-parser=h264,hevc,vp9,av1,mpeg4video,mpegvideo,mjpeg,aac,ac3,mpegaudio \
    --enable-decoder=h264,hevc,vp9,libdav1d,mpeg4,h263,mjpeg,prores,aac,mpeg1video,mpeg2video,msmpeg4v1,msmpeg4v2,msmpeg4v3,dvvideo,svq1,svq3,cinepak \
    --enable-bsf=filter_units,h264_metadata,hevc_metadata,aac_adtstoasc \
    --enable-filter=scale,format,null,transpose,hflip,vflip,zscale,tonemap \
    --enable-encoder=png \
    --enable-muxer=image2,mov"

FROM ffmpeg-source AS ffmpeg
RUN ./configure $FFMPEG_OPTIONS && make -j"$(nproc)" && make install \
    && $FFMPEG_TRIM && rm /opt/ffmpeg/lib/*.so

# The same build for the transcoder on Intel graphics, with what the copies of
# videos need:
# decoding, scaling and H.264 encoding through VAAPI, tone mapping HDR with
# OpenCL on frames shared with VAAPI, AAC sound and the MP4 muxer.
FROM ffmpeg-source AS ffmpeg-intel
RUN apt-get update \
    && apt-get install --yes --no-install-recommends libva-dev ocl-icd-opencl-dev opencl-c-headers \
    && rm -rf /var/lib/apt/lists/*
RUN ./configure $FFMPEG_OPTIONS \
        --enable-vaapi --enable-opencl \
        --enable-hwaccel=h264_vaapi,hevc_vaapi,vp9_vaapi,av1_vaapi \
        --enable-filter=scale_vaapi,tonemap_opencl,hwmap,hwupload,hwdownload,aformat,aresample,anull \
        --enable-decoder=alac,pcm_s16le,pcm_s24le,pcm_u8,ac3,eac3,mp2,mp3 \
        --enable-encoder=h264_vaapi,aac \
        --enable-muxer=mp4 \
    && grep -q '^#define HAVE_VAAPI_DRM 1' config.h \
    && grep -q '^#define HAVE_OPENCL_VAAPI_INTEL_MEDIA 1' config.h \
    && make -j"$(nproc)" && make install \
    && $FFMPEG_TRIM && rm /opt/ffmpeg/lib/*.so

# The same build for the transcoder on AMD graphics, without OpenCL: decoding, scaling and H.264
# encoding through VAAPI, HDR tone mapping on the CPU, AAC sound and the MP4 muxer.
FROM ffmpeg-source AS ffmpeg-amd
RUN apt-get update \
    && apt-get install --yes --no-install-recommends libva-dev \
    && rm -rf /var/lib/apt/lists/*
RUN ./configure $FFMPEG_OPTIONS \
        --enable-vaapi \
        --enable-hwaccel=h264_vaapi,hevc_vaapi,vp9_vaapi,av1_vaapi \
        --enable-filter=scale_vaapi,hwmap,hwupload,hwdownload,aformat,aresample,anull \
        --enable-decoder=alac,pcm_s16le,pcm_s24le,pcm_u8,ac3,eac3,mp2,mp3 \
        --enable-encoder=h264_vaapi,aac \
        --enable-muxer=mp4 \
    && grep -q '^#define HAVE_VAAPI_DRM 1' config.h \
    && make -j"$(nproc)" && make install \
    && $FFMPEG_TRIM && rm /opt/ffmpeg/lib/*.so

# Backport Debian's LibRaw to trixie for current camera support. Verify the
# descriptor and let dpkg-source verify the source archives it lists.
FROM debian:trixie-slim AS libraw
RUN apt-get update \
    && apt-get install --yes --no-install-recommends \
        build-essential ca-certificates curl debhelper dh-sequence-pkgkde-symbolshelper \
        liblcms2-dev libjpeg-dev pkgconf xz-utils \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
# Fixes from LibRaw's repository that no release holds yet, both in the reading
# of CR3. Drop each once the backported source holds it. A patch changes an internal
# function, so the check of the exported symbols is off.
COPY deploy/libraw/*.patch patches/
# The source comes from snapshot.debian.org: the archive itself drops a version
# as soon as a newer one replaces it, which breaks the build.
RUN base=https://snapshot.debian.org/archive/debian/20261106T082430Z/pool/main/libr/libraw \
    && for file in libraw_0.22.3-1exp1.dsc libraw_0.22.3-1exp1.debian.tar.xz libraw_0.22.3.orig.tar.gz; do \
        curl --retry 5 -fsSLO "$base/$file" || exit 1; \
    done \
    && echo '4d42ba9326350dd1186ae3330f0bd49ad16cfaa1c8b6ed267c29a6a3139c02b9  libraw_0.22.3-1exp1.dsc' | sha256sum -c - \
    && dpkg-source --no-check-signature -x libraw_0.22.3-1exp1.dsc \
    && cd libraw-0.22.3 \
    && for fix in ../patches/*.patch; do patch -p1 --fuzz=0 < "$fix" || exit 1; done \
    && grep -q 'debhelper-compat (= 14)' debian/control \
    && sed -i 's/debhelper-compat (= 14)/debhelper-compat (= 13)/' debian/control \
    && DPKG_GENSYMBOLS_CHECK_LEVEL=0 dpkg-buildpackage -B -us -uc \
    && mkdir /out \
    && cp ../libraw25_*.deb ../libraw-dev_*.deb /out/ \
    && mkdir /licenses && cp ../patches/*.patch /licenses/ \
    && printf '%s\n' \
        "LibRaw, built from Debian's source package with the patches beside this file." \
        "Source: $base/libraw_0.22.3-1exp1.dsc" \
        "Its license is in the copyright file of the package under /usr/share/doc." \
        > /licenses/SOURCE.txt

FROM golang:1.27-trixie AS backend
RUN --mount=type=bind,from=libraw,source=/out,target=/tmp/libraw \
    apt-get update \
    && apt-get install --yes --no-install-recommends \
        libvips-dev libheif-plugin-libde265 libimage-exiftool-perl libdav1d7 libzimg2 \
        /tmp/libraw/libraw25_*.deb /tmp/libraw/libraw-dev_*.deb \
    && rm -rf /var/lib/apt/lists/*
COPY --from=ffmpeg /opt/ffmpeg/lib /opt/ffmpeg/lib
COPY --from=ffmpeg /opt/ffmpeg/bin/ffmpeg /opt/ffmpeg/bin/ffprobe /usr/local/bin/
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./

# The tests of library folders run a second time as a user: two need files that cannot be read,
# which root always can.
# Runs the tests against libvips from the same Debian release as production,
# with the transcoder's Intel ffmpeg as ffmpeg-intel, so that its filter
# options are checked against the build that runs them.
FROM backend AS test
RUN apt-get update \
    && apt-get install --yes --no-install-recommends libva2 libva-drm2 ocl-icd-libopencl1 \
    && rm -rf /var/lib/apt/lists/*
# Its libraries stay apart from those of the application's build.
COPY --from=ffmpeg-intel /opt/ffmpeg/lib /opt/ffmpeg-intel/lib
COPY --from=ffmpeg-intel /opt/ffmpeg/bin/ffmpeg /opt/ffmpeg-intel/bin/ffmpeg
RUN printf '#!/bin/sh\nLD_LIBRARY_PATH=/opt/ffmpeg-intel/lib exec /opt/ffmpeg-intel/bin/ffmpeg "$@"\n' > /usr/local/bin/ffmpeg-intel \
    && chmod +x /usr/local/bin/ffmpeg-intel
# The warm processes of the media service, which its tests start.
COPY deploy/warm-exif.pl deploy/warm-exif.t /src/deploy/
COPY deploy/warm-jpeg.c /tmp/warm-jpeg.c
RUN cc -O2 -Wall -Wextra -Werror /tmp/warm-jpeg.c -o /usr/local/bin/magellanica-warm-jpeg $(pkg-config --cflags --libs vips)
# The cleanup of the media service is tested as the first process of the container, as it runs.
CMD ["sh", "-c", "magellanica-warm-jpeg --check && perl /src/deploy/warm-exif.t && go vet ./... && go test ./... && go test -c -o /tmp/parse.test ./internal/parse && go test -c -o /tmp/library.test ./internal/library && (cd internal/library && HOME=/tmp setpriv --reuid=1000 --regid=1000 --clear-groups /tmp/library.test -test.v) && cd internal/parse && exec /tmp/parse.test -test.run '^TestSandbox' -test.v -test.timeout 60s"]

# Regenerates the fixtures of internal/media. Making the sample videos needs
# Debian's full ffmpeg, with lavfi and libx264, and the DNG files python3.
FROM backend AS fixtures
RUN rm /usr/local/bin/ffmpeg /usr/local/bin/ffprobe \
    && apt-get update \
    && apt-get install --yes --no-install-recommends libvips-tools libheif-plugin-x265 ffmpeg python3 \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src/backend/internal/media/testdata
CMD ["sh", "generate.sh"]

FROM backend AS build
COPY deploy/licenses-go.sh /tmp/
RUN sh /tmp/licenses-go.sh /licenses/go.txt ./cmd/magellanica-photos ./cmd/imgbench
COPY --from=frontend /src/frontend/dist/ internal/web/dist/
# Written to the log at start.
ARG VERSION=dev
RUN mkdir /out && go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/ ./cmd/magellanica-photos ./cmd/imgbench
COPY deploy/warm-jpeg.c /tmp/warm-jpeg.c
RUN cc -O2 -Wall -Wextra -Werror /tmp/warm-jpeg.c -o /out/magellanica-warm-jpeg $(pkg-config --cflags --libs vips)

# The transcoder needs no cgo, and so neither libvips nor the frontend.
FROM golang:1.27-trixie AS transcoder-build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY deploy/licenses-go.sh /tmp/
RUN CGO_ENABLED=0 sh /tmp/licenses-go.sh /licenses/go.txt ./cmd/magellanica-photos-transcoder
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/magellanica-photos-transcoder ./cmd/magellanica-photos-transcoder

# ca-certificates: sign-in through a provider fetches its address over HTTPS, which fails with
# "certificate signed by unknown authority" without the CA bundle.
FROM debian:trixie-slim AS runtime
RUN --mount=type=bind,from=libraw,source=/out,target=/tmp/libraw \
    apt-get update \
    && apt-get install --yes --no-install-recommends \
        ca-certificates libvips42t64 libheif-plugin-libde265 libimage-exiftool-perl libdav1d7 libzimg2 \
        /tmp/libraw/libraw25_*.deb \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/ /usr/local/bin/
# The warm ExifTool of the media service, and the picture it starts with.
COPY deploy/warm-exif.pl /usr/local/share/magellanica-photos/warm-exif.pl
COPY backend/internal/media/testdata/rotated.jpg /usr/local/share/magellanica-photos/warm.jpg
COPY LICENSE NOTICE.md /usr/share/doc/magellanica-photos/
# What the licenses of the other code in the image ask to be handed out with it. Debian's
# packages bring theirs.
COPY --from=build /licenses/go.txt /usr/share/doc/magellanica-photos/third-party/go.txt
COPY --from=frontend /licenses/javascript.txt /usr/share/doc/magellanica-photos/third-party/javascript.txt
COPY --from=ffmpeg-source /licenses/ /usr/share/doc/magellanica-photos/third-party/ffmpeg/
COPY --from=libraw /licenses/ /usr/share/doc/magellanica-photos/third-party/libraw/
# libvips allocates from several threads, and glibc gives each thread an arena
# of its own that keeps freed memory. On the NAS on 2026-11-28 the process
# held 680 MiB after the previews of a whole library were hashed; with two
# arenas, 120 MiB while an upload of many photos was processed.
ENV MALLOC_ARENA_MAX=2
EXPOSE 8080
CMD ["magellanica-photos", "serve"]

# The base of the transcoder's images: the service, and ffmpeg's libraries
# from Debian, without libvips. It runs as the application does, so that it
# can write the copies into the cache.
FROM debian:trixie-slim AS transcoder
RUN apt-get update \
    && apt-get install --yes --no-install-recommends libdav1d7 libzimg2 libva2 libva-drm2 vainfo \
    && rm -rf /var/lib/apt/lists/*
COPY --from=transcoder-build /out/magellanica-photos-transcoder /usr/local/bin/
COPY LICENSE NOTICE.md /usr/share/doc/magellanica-photos/
COPY --from=transcoder-build /licenses/go.txt /usr/share/doc/magellanica-photos/third-party/go.txt
COPY --from=ffmpeg-source /licenses/ /usr/share/doc/magellanica-photos/third-party/ffmpeg/
EXPOSE 8091
CMD ["magellanica-photos-transcoder"]

# The transcoder for Intel graphics, amd64 only, published as
# magellanica-photos-transcoder:latest-intel: Debian's non-free iHD driver, whose
# prebuilt GPU kernels encode faster than the free build, and Intel's OpenCL
# runtime, which Debian trixie does not package, from Intel's releases.
FROM transcoder AS transcoder-intel
# The compiler's packages carry the notices of what it includes, not its own license.
COPY deploy/licenses/intel-graphics-compiler.txt /usr/share/doc/magellanica-photos/third-party/
ARG COMPUTE_RUNTIME=26.40.40196.8
ARG GMMLIB=22.10.2
ARG IGC=2.42.6+23070
RUN sed -i 's/^Components: main$/Components: main non-free/' /etc/apt/sources.list.d/debian.sources \
    && apt-get update \
    && apt-get install --yes --no-install-recommends ca-certificates curl \
    && mkdir /tmp/intel && cd /tmp/intel \
    && cr="https://github.com/intel/compute-runtime/releases/download/${COMPUTE_RUNTIME}" \
    && igc="https://github.com/intel/intel-graphics-compiler/releases/download/v${IGC%+*}" \
    && curl -fsSLO "$cr/intel-opencl-icd_${COMPUTE_RUNTIME}-0_amd64.deb" \
    && curl -fsSLO "$cr/libigdgmm12_${GMMLIB}_amd64.deb" \
    && curl -fsSLO "$igc/intel-igc-core-2_${IGC}_amd64.deb" \
    && curl -fsSLO "$igc/intel-igc-opencl-2_${IGC}_amd64.deb" \
    && printf '%s  %s\n' \
        96046069e94680b761df6e83ddc64244721178b826e3e1f8af3ca104cfd0c7c2 "intel-opencl-icd_${COMPUTE_RUNTIME}-0_amd64.deb" \
        053fceadb84a1d2f9a30a0d1bc9b16424b3f1a90cc49900fcd80aadcf25c8a4d "libigdgmm12_${GMMLIB}_amd64.deb" \
        e20539632f2d99875d8f8b225d5da58b31f98baa54bb47c6328aa98ec473ab9d "intel-igc-core-2_${IGC}_amd64.deb" \
        7f5593cf828503ffb8450967768bde9209e22753bc576296e846b5a751011fa3 "intel-igc-opencl-2_${IGC}_amd64.deb" \
        | sha256sum -c - \
    && apt-get install --yes --no-install-recommends \
        intel-media-va-driver-non-free ocl-icd-libopencl1 ./*.deb \
    && apt-get purge --yes --auto-remove curl \
    && cd / && rm -rf /tmp/intel /var/lib/apt/lists/*
COPY --from=ffmpeg-intel /opt/ffmpeg/lib /opt/ffmpeg/lib
COPY --from=ffmpeg-intel /opt/ffmpeg/bin/ffmpeg /opt/ffmpeg/bin/ffprobe /usr/local/bin/
ENV LIBVA_DRIVER_NAME=iHD
USER 1000:1000

# The transcoder for AMD graphics, amd64 only, published as
# magellanica-photos-transcoder:latest-amd: Mesa's radeonsi driver.
FROM transcoder AS transcoder-amd
RUN apt-get update \
    && apt-get install --yes --no-install-recommends mesa-va-drivers \
    && rm -rf /var/lib/apt/lists/*
COPY --from=ffmpeg-amd /opt/ffmpeg/lib /opt/ffmpeg/lib
COPY --from=ffmpeg-amd /opt/ffmpeg/bin/ffmpeg /opt/ffmpeg/bin/ffprobe /usr/local/bin/
ENV LIBVA_DRIVER_NAME=radeonsi
USER 1000:1000

# The default image, for every platform.
FROM runtime
COPY --from=ffmpeg /opt/ffmpeg/lib /opt/ffmpeg/lib
COPY --from=ffmpeg /opt/ffmpeg/bin/ffmpeg /opt/ffmpeg/bin/ffprobe /usr/local/bin/
# A new volume takes the owner and the mode of the folder it is first mounted on. The
# application, whatever user it runs as, makes the socket of the media service in /run/media.
RUN install -d -o 1000 -g 1000 /data /data/library /data/cache && install -d -m 1777 /run/media
USER 1000:1000
