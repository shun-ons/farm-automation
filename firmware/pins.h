#ifndef PINS_H
#define PINS_H

constexpr int LORA_RX_PIN = 20;  // XIAO D7 <- EV2 TXD
constexpr int LORA_TX_PIN = 21;  // XIAO D6 -> EV2 RXD
constexpr int LORA_M0_PIN = 4;   // XIAO D2
constexpr int LORA_M1_PIN = 5;   // XIAO D3
constexpr int LORA_AUX_PIN = 3;  // XIAO D1

// TODO: 実機センサーの配線確定後にGPIO番号を追加する。

#endif
