#ifndef APP_CONFIG_H
#define APP_CONFIG_H

#include <stdint.h>
#include <stddef.h>

constexpr unsigned long SERIAL_BAUD_RATE = 115200;
constexpr char DEVICE_ID[] = "field-node-01";
constexpr unsigned long SEND_INTERVAL_MS = 10000;
constexpr uint32_t RESPONSE_TIMEOUT_MS = 5000;
// JSON最大199バイトと文字列終端。送信時は終端文字の代わりにLFを付ける。
constexpr size_t TX_BUFFER_SIZE = 200;

constexpr float DUMMY_SOIL_MOISTURE = 35.2f;
constexpr float DUMMY_TEMPERATURE = 25.0f;
constexpr float DUMMY_HUMIDITY = 60.0f;

constexpr uint8_t SHT40_I2C_ADDRESS = 0x44;
constexpr uint32_t SHT40_I2C_FREQUENCY = 100000;
constexpr uint16_t SHT40_I2C_TIMEOUT_MS = 50;
constexpr unsigned long SHT40_MEASUREMENT_WAIT_MS = 10;
constexpr unsigned long SHT40_CHECK_INTERVAL_MS = 2000;

constexpr uint8_t SOIL_ADC_RESOLUTION_BITS = 12;
constexpr unsigned long SOIL_CHECK_INTERVAL_MS = 2000;

// TODO: 実機設定が確定したら受信バッファ容量と無線設定を追加する。

#endif
