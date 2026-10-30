#ifndef TYPES_H
#define TYPES_H

#include <stdint.h>

struct telemetry_t {
    uint32_t sequence;
    float soil_moisture; // Sensor output voltage in mV.
    float temperature;
    float humidity;
};

struct server_response_t {
    uint32_t sequence;
    bool success;
    bool water_required;
    char message[64];
};

#endif
