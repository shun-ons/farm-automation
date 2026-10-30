#include <Arduino.h>
#include <Wire.h>

#include "app_config.h"
#include "pins.h"
#include "sht40.h"

namespace {
bool is_initialized = false;
constexpr uint8_t MEASURE_HIGH_PRECISION = 0xFD;

uint8_t sht40_checksum(const uint8_t *data)
{
    uint8_t checksum = 0xFF;
    for (int index = 0; index < 2; ++index) {
        checksum ^= data[index];
        for (int bit = 0; bit < 8; ++bit) {
            checksum = (checksum & 0x80) ? (checksum << 1) ^ 0x31 : checksum << 1;
        }
    }
    return checksum;
}
}

bool sht40_init()
{
    is_initialized = false;
    if (!Wire.begin(SHT40_SDA_PIN, SHT40_SCL_PIN, SHT40_I2C_FREQUENCY)) {
        return false;
    }
    Wire.setTimeOut(SHT40_I2C_TIMEOUT_MS);
    delay(1);  // 電源投入直後の起動時間を確保する。
    Wire.beginTransmission(SHT40_I2C_ADDRESS);
    is_initialized = Wire.endTransmission() == 0;
    return is_initialized;
}

bool sht40_read(float *temperature, float *humidity)
{
    if (!is_initialized || temperature == nullptr || humidity == nullptr) {
        return false;
    }
    Wire.beginTransmission(SHT40_I2C_ADDRESS);
    const size_t written = Wire.write(MEASURE_HIGH_PRECISION);
    const uint8_t result = Wire.endTransmission();
    if (written != 1 || result != 0) {
        return false;
    }
    delay(SHT40_MEASUREMENT_WAIT_MS);
    uint8_t data[6];
    if (Wire.requestFrom(SHT40_I2C_ADDRESS, sizeof(data)) != sizeof(data)) {
        return false;
    }
    for (size_t index = 0; index < sizeof(data); ++index) {
        const int value = Wire.read();
        if (value < 0) {
            return false;
        }
        data[index] = static_cast<uint8_t>(value);
    }
    if (sht40_checksum(data) != data[2] || sht40_checksum(data + 3) != data[5]) {
        return false;
    }
    const uint16_t raw_temperature = (static_cast<uint16_t>(data[0]) << 8) | data[1];
    const uint16_t raw_humidity = (static_cast<uint16_t>(data[3]) << 8) | data[4];
    const float measured_humidity = -6.0f + 125.0f * raw_humidity / 65535.0f;
    *temperature = -45.0f + 175.0f * raw_temperature / 65535.0f;
    *humidity = measured_humidity < 0.0f ? 0.0f :
                measured_humidity > 100.0f ? 100.0f : measured_humidity;
    return true;
}
