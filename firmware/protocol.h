#ifndef PROTOCOL_H
#define PROTOCOL_H

#include <stddef.h>

#include "types.h"

bool protocol_encode_telemetry(
    const telemetry_t *telemetry, char *buffer, size_t buffer_size);

#endif
