#include "protocol.h"

#include <cmath>
#include <cstdio>
#include <inttypes.h>

#include "app_config.h"

namespace {
bool protocol_device_id_valid()
{
    const size_t length = sizeof(DEVICE_ID) - 1;
    if (length == 0 || length > 32) {
        return false;
    }
    for (size_t index = 0; index < length; ++index) {
        const char character = DEVICE_ID[index];
        if (!((character >= 'a' && character <= 'z') ||
              (character >= 'A' && character <= 'Z') ||
              (character >= '0' && character <= '9') ||
              character == '-' || character == '_')) {
            return false;
        }
    }
    return true;
}
}

bool protocol_encode_telemetry(
    const telemetry_t *telemetry, char *buffer, size_t buffer_size)
{
    if (buffer == nullptr || buffer_size == 0) {
        return false;
    }
    buffer[0] = '\0';
    if (telemetry == nullptr || telemetry->sequence == 0 || !protocol_device_id_valid()) {
        return false;
    }
    if (!std::isfinite(telemetry->soil_moisture) ||
        !std::isfinite(telemetry->temperature) || !std::isfinite(telemetry->humidity) ||
        telemetry->soil_moisture < 0.0f || telemetry->soil_moisture > 100.0f ||
        telemetry->temperature < -30.0f || telemetry->temperature > 70.0f ||
        telemetry->humidity < 0.0f || telemetry->humidity > 100.0f) {
        return false;
    }

    const int length = std::snprintf(
        buffer, buffer_size,
        "{\"type\":\"telemetry\",\"device_id\":\"%s\",\"sequence\":%" PRIu32
        ",\"soil_moisture\":%.1f,\"temperature\":%.1f,\"humidity\":%.1f}",
        DEVICE_ID, telemetry->sequence, static_cast<double>(telemetry->soil_moisture),
        static_cast<double>(telemetry->temperature), static_cast<double>(telemetry->humidity));
    if (length < 0 || static_cast<size_t>(length) >= buffer_size ||
        static_cast<size_t>(length) >= TX_BUFFER_SIZE) {
        buffer[0] = '\0';
        return false;
    }
    return true;
}
