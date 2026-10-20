#include "sensors.h"

#include "app_config.h"

namespace {
bool is_initialized = false;
}

bool sensors_init()
{
    // TODO: センサーの型番と配線が確定したら実機の初期化・読取へ置き換える。
    is_initialized = true;
    return true;
}

bool sensors_read(float *soil_moisture, float *temperature, float *humidity)
{
    if (!is_initialized || soil_moisture == nullptr || temperature == nullptr ||
        humidity == nullptr) {
        return false;
    }

    *soil_moisture = DUMMY_SOIL_MOISTURE;
    *temperature = DUMMY_TEMPERATURE;
    *humidity = DUMMY_HUMIDITY;
    return true;
}
