#include "sensors.h"

#include <Arduino.h>
#include <cmath>
#include "app_config.h"
#include "pins.h"
#include "sht40.h"

namespace {
bool is_initialized = false;
}

bool sensors_init()
{
    is_initialized = false;
    pinMode(SOIL_MOISTURE_PIN, INPUT);
    analogReadResolution(SOIL_ADC_RESOLUTION_BITS);
    analogSetPinAttenuation(SOIL_MOISTURE_PIN, ADC_11db);
    is_initialized = sht40_init();
    return is_initialized;
}

bool sensors_read(float *soil_moisture, float *temperature, float *humidity)
{
    if (!is_initialized || soil_moisture == nullptr || temperature == nullptr ||
        humidity == nullptr) {
        return false;
    }

    float measured_temperature;
    float measured_humidity;
    if (!sht40_read(&measured_temperature, &measured_humidity) ||
        !std::isfinite(measured_temperature) || !std::isfinite(measured_humidity) ||
        measured_temperature < -30.0f || measured_temperature > 70.0f ||
        measured_humidity < 0.0f || measured_humidity > 100.0f) {
        return false;
    }
    const uint32_t measured_millivolts = analogReadMilliVolts(SOIL_MOISTURE_PIN);
    if (measured_millivolts > SOIL_MAX_MILLIVOLTS) {
        return false;
    }
    *soil_moisture = static_cast<float>(measured_millivolts);
    *temperature = measured_temperature;
    *humidity = measured_humidity;
    return true;
}
