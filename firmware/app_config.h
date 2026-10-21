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

// TODO: 実機設定が確定したら受信バッファ容量と無線設定を追加する。

#endif
