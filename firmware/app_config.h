#ifndef APP_CONFIG_H
#define APP_CONFIG_H

#include <stdint.h>

constexpr unsigned long SERIAL_BAUD_RATE = 115200;
constexpr char DEVICE_ID[] = "field-node-01";
constexpr unsigned long SEND_INTERVAL_MS = 10000;
constexpr uint32_t RESPONSE_TIMEOUT_MS = 5000;

// TODO: LoRa機器の最大ペイロード長が確定したらバッファ容量と無線設定を追加する。

#endif
