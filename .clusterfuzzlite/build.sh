#!/bin/bash -eu
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# ClusterFuzzLite runs this in the image of the Dockerfile. Blood cannot link a
# program for libFuzzer, so it writes LLVM IR and clang builds the target.

blood pkg fetch
blood build fuzz --cdylib --emit-ir -o "$WORK/ir"
cd "$WORK/ir"
flags=$(grep -oP '^cflags: \K.+' MANIFEST.txt)

# Blood's runtime leaves a call that traps with longjmp, so it must not be
# instrumented.
$CC $flags -c ./*-rt.ll -o rt.o
rm ./*-rt.ll

# The address sanitizer checks only functions with this attribute, and Blood
# does not set it.
if [ "$SANITIZER" = address ]; then
  sed -i '/^attributes #/s/ = { /&sanitize_address /' ./*.ll
fi
printf '%s\0' ./*.ll | xargs -0 -n 1 -P "$(nproc)" $CC $flags $CFLAGS -c
$CC $CFLAGS -c "$SRC/screen.c"
$CXX $CXXFLAGS $LIB_FUZZING_ENGINE ./*.o -o "$OUT/screen"
