#ifndef PROTOCOL_H
#define PROTOCOL_H

#include <stddef.h>

#include "types.h"

bool protocol_encode_telemetry(
    const telemetry_t *telemetry, char *buffer, size_t buffer_size);
bool protocol_decode_response(const char *payload, server_response_t *response);

#endif
