// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// An exported function of Blood that traps returns 0 and prints nothing, and
// libFuzzer notices only a program that stops.

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

int32_t gapdiff_fuzz_screen(const uint8_t *input, size_t size);
int32_t blood_last_trap_code(void);
const char *blood_last_trap_msg(void);

int LLVMFuzzerTestOneInput(const uint8_t *input, size_t size) {
    if (gapdiff_fuzz_screen(input, size) == 0) {
        fprintf(stderr, "Blood trap %d: %s\n", (int)blood_last_trap_code(), blood_last_trap_msg());
        abort();
    }
    return 0;
}
