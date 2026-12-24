# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

FROM gcr.io/oss-fuzz-base/base-builder:v1@sha256:6f68d13622ef46991d1d5b2a04164dd5c3fa0cd87d520b434b3d367e2b30d1db

# The version of Blood and its checksum are read from the files that CI uses,
# so that an update of Blood has no other place to change.
WORKDIR /blood
COPY workspace.blood .github/actions/blood/action.yml ./
RUN version=$(grep -oP 'toolchain: "\K[^"]+' workspace.blood) \
    && sum=$(grep -oP 'archive=linux-x86_64.tar.gz sum=\K\w+' action.yml) \
    && archive=blood-$version-linux-x86_64.tar.gz \
    && curl -fsSLO --retry 3 "https://github.com/anomalyco/blood/releases/download/v$version/$archive" \
    && echo "$sum  $archive" | sha256sum -c \
    && tar -xzf "$archive" \
    && rm "$archive"
ENV PATH=/blood:$PATH

COPY .clusterfuzzlite/build.sh .clusterfuzzlite/screen.c $SRC/
WORKDIR $SRC/gapdiff
COPY workspace.blood package.lock ./
COPY app app
COPY core core
COPY drive drive
COPY fuzz fuzz
COPY tools tools
