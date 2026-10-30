#ifndef APP_CONFIG_H
#define APP_CONFIG_H

#include <stdint.h>
#include <stddef.h>

constexpr unsigned long SERIAL_BAUD_RATE = 115200;
constexpr char DEVICE_ID[] = "field-node-01";
constexpr unsigned long SEND_INTERVAL_MS = 10000;
constexpr uint32_t RESPONSE_TIMEOUT_MS = 5000;
constexpr unsigned long LORA_CONFIG_BAUD_RATE = 9600;
constexpr unsigned long LORA_BAUD_RATE = 9600;
constexpr uint32_t LORA_TX_TIMEOUT_MS = 1000;
constexpr uint32_t LORA_PARTIAL_TIMEOUT_MS = 2000;
constexpr uint32_t LORA_CHECK_TIMEOUT_MS = 1000;
constexpr uint32_t LORA_MODE_SETTLE_MS = 100;
constexpr uint32_t LORA_AUX_STABLE_MS = 2;
constexpr uint32_t LORA_RESPONSE_QUIET_MS = 20;
// EV2 22S(JP) R2用、0x00～0x05: addr=1, UART9600, SF9/BW125, 200B,
// 送信出力は正誤表に従い01(12～13dBm)、CH0、透過送信、RSSI付加なし。
constexpr uint8_t LORA_FIELD_CONFIG[] = {0x00, 0x01, 0x70, 0x01, 0x00, 0x00};
// JSON最大199バイトと文字列終端。送信時は終端文字の代わりにLFを付ける。
constexpr size_t TX_BUFFER_SIZE = 200;
constexpr size_t RX_BUFFER_SIZE = 200;

constexpr float DUMMY_SOIL_MOISTURE = 2500.0f;
constexpr float DUMMY_TEMPERATURE = 25.0f;
constexpr float DUMMY_HUMIDITY = 60.0f;

constexpr uint8_t SHT40_I2C_ADDRESS = 0x44;
constexpr uint32_t SHT40_I2C_FREQUENCY = 100000;
constexpr uint16_t SHT40_I2C_TIMEOUT_MS = 50;
constexpr unsigned long SHT40_MEASUREMENT_WAIT_MS = 10;
constexpr unsigned long SHT40_CHECK_INTERVAL_MS = 2000;

constexpr uint8_t SOIL_ADC_RESOLUTION_BITS = 12;
constexpr unsigned long SOIL_CHECK_INTERVAL_MS = 2000;

#endif
