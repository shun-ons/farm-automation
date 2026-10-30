#ifndef PINS_H
#define PINS_H

constexpr int LORA_RX_PIN = 20;  // XIAO D7 <- EV2 TXD
constexpr int LORA_TX_PIN = 21;  // XIAO D6 -> EV2 RXD
constexpr int LORA_M0_PIN = 4;   // XIAO D2
constexpr int LORA_M1_PIN = 5;   // XIAO D3
constexpr int LORA_AUX_PIN = 3;  // XIAO D1

constexpr int SHT40_SDA_PIN = 6;  // XIAO D4
constexpr int SHT40_SCL_PIN = 7;  // XIAO D5
constexpr int SOIL_MOISTURE_PIN = 2;  // XIAO D0 / A0

#endif
