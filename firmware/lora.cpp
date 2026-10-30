#include <Arduino.h>
#include <driver/gpio.h>
#include <driver/uart.h>
#include <cstring>

#include "app_config.h"
#include "lora.h"
#include "pins.h"

namespace {
HardwareSerial lora_serial(1);
bool is_initialized = false;
bool is_normal_mode = false;
uint8_t received_line[RX_BUFFER_SIZE]{};
size_t received_length = 0;
uint32_t last_byte_at = 0;
bool is_discarding = false;
constexpr uint8_t READ_COMMAND = 0xC1;
constexpr uint8_t CONFIG_START_ADDRESS = 0x00;
constexpr size_t RESPONSE_HEADER_SIZE = 3;
constexpr size_t MAX_STALE_BYTES = 256;
constexpr uint8_t STRICT_MODE_FLAG = 0x40;

bool lora_wait_ready()
{
    const uint32_t start = millis();
    uint32_t high_since = start;
    while (static_cast<uint32_t>(millis() - start) < LORA_CHECK_TIMEOUT_MS) {
        if (!lora_aux_is_ready()) {
            high_since = millis();
        } else if (static_cast<uint32_t>(millis() - high_since) >= LORA_AUX_STABLE_MS) {
            return true;
        }
        delay(1);
    }
    return false;
}
}

bool lora_aux_is_ready()
{
    return digitalRead(LORA_AUX_PIN) == HIGH;
}

bool lora_check_init()
{
    is_initialized = false;
    is_normal_mode = false;
    received_length = 0;
    is_discarding = false;
    // 内部プルアップに合わせてHighを先に設定し、通常送信モードへの遷移を避ける。
    if (gpio_set_level(static_cast<gpio_num_t>(LORA_M0_PIN), HIGH) != ESP_OK ||
        gpio_set_level(static_cast<gpio_num_t>(LORA_M1_PIN), HIGH) != ESP_OK) {
        return false;
    }
    pinMode(LORA_M0_PIN, OUTPUT);
    pinMode(LORA_M1_PIN, OUTPUT);
    pinMode(LORA_AUX_PIN, INPUT_PULLDOWN);
    lora_serial.begin(LORA_CONFIG_BAUD_RATE, SERIAL_8N1, LORA_RX_PIN, LORA_TX_PIN);
    delay(LORA_MODE_SETTLE_MS);
    is_initialized = lora_wait_ready();
    return is_initialized;
}

namespace {
bool lora_config_command(const uint8_t *command, size_t command_length,
                         uint8_t address, uint8_t count, uint8_t *registers)
{
    if (!is_initialized || is_normal_mode) {
        return false;
    }
    if (!lora_wait_ready()) {
        return false;
    }
    for (size_t i = 0; i < MAX_STALE_BYTES && lora_serial.available() > 0; ++i) {
        lora_serial.read();
    }
    if (lora_serial.available() > 0) {
        return false;
    }

    if (lora_serial.write(command, command_length) != command_length) {
        return false;
    }

    uint8_t response[RESPONSE_HEADER_SIZE + 8]{};
    const size_t response_size = RESPONSE_HEADER_SIZE + count;
    size_t received = 0;
    const uint32_t start = millis();
    uint32_t last_byte_at = start;
    while (static_cast<uint32_t>(millis() - start) < LORA_CHECK_TIMEOUT_MS) {
        if (lora_serial.available() > 0) {
            const int value = lora_serial.read();
            if (value < 0 || received == response_size) {
                return false;
            }
            response[received++] = static_cast<uint8_t>(value);
            last_byte_at = millis();
        } else if (received == response_size &&
                   static_cast<uint32_t>(millis() - last_byte_at) >= LORA_RESPONSE_QUIET_MS) {
            if (response[0] != READ_COMMAND || response[1] != address || response[2] != count) {
                return false;
            }
            std::memcpy(registers, response + RESPONSE_HEADER_SIZE, count);
            return true;
        }
        delay(1);
    }
    return false;
}
}

bool lora_read_config(uint8_t *registers, size_t capacity)
{
    if (registers == nullptr || capacity < LORA_CONFIG_REGISTER_COUNT) {
        return false;
    }
    const uint8_t command[] = {READ_COMMAND, CONFIG_START_ADDRESS,
                              static_cast<uint8_t>(LORA_CONFIG_REGISTER_COUNT)};
    return lora_config_command(command, sizeof(command), CONFIG_START_ADDRESS,
                               LORA_CONFIG_REGISTER_COUNT, registers);
}

bool lora_read_device_info(uint8_t *registers, size_t capacity)
{
    if (registers == nullptr || capacity < 2) {
        return false;
    }
    const uint8_t command[] = {READ_COMMAND, 0x08, 2};
    return lora_config_command(command, sizeof(command), 0x08, 2, registers);
}

bool lora_apply_field_config()
{
    // Strict Modeが無効なら、拡張レジスタの付加情報ビットは動作に影響しない。
    uint8_t version_and_flags[2]{};
    if (!lora_read_device_info(version_and_flags, sizeof(version_and_flags)) ||
        version_and_flags[0] != 0x20 || (version_and_flags[1] & STRICT_MODE_FLAG) != 0) {
        return false;
    }

    constexpr uint8_t WRITE_COMMAND = 0xC0;
    constexpr size_t WRITE_REGISTER_COUNT = 8;
    const uint8_t command[] = {
        WRITE_COMMAND, CONFIG_START_ADDRESS, WRITE_REGISTER_COUNT,
        LORA_FIELD_CONFIG[0], LORA_FIELD_CONFIG[1], LORA_FIELD_CONFIG[2],
        LORA_FIELD_CONFIG[3], LORA_FIELD_CONFIG[4], LORA_FIELD_CONFIG[5],
        0x00, 0x00  // 初期疎通用の共通キー。認証用途には使わない。
    };
    uint8_t echoed[WRITE_REGISTER_COUNT]{};
    if (!lora_config_command(command, sizeof(command), CONFIG_START_ADDRESS,
                             WRITE_REGISTER_COUNT, echoed) ||
        std::memcmp(echoed, command + RESPONSE_HEADER_SIZE, WRITE_REGISTER_COUNT) != 0) {
        return false;
    }
    uint8_t actual[LORA_CONFIG_REGISTER_COUNT]{};
    return lora_read_config(actual, sizeof(actual)) &&
           std::memcmp(actual, LORA_FIELD_CONFIG, sizeof(actual)) == 0;
}

bool lora_init()
{
    if (!lora_check_init()) {
        return false;
    }
    uint8_t config[LORA_CONFIG_REGISTER_COUNT]{};
    uint8_t info[2]{};
    if (!lora_read_config(config, sizeof(config)) ||
        std::memcmp(config, LORA_FIELD_CONFIG, sizeof(config)) != 0 ||
        !lora_read_device_info(info, sizeof(info)) ||
        info[0] != 0x20 || (info[1] & STRICT_MODE_FLAG) != 0) {
        return false;
    }
    if (gpio_set_level(static_cast<gpio_num_t>(LORA_M0_PIN), LOW) != ESP_OK ||
        gpio_set_level(static_cast<gpio_num_t>(LORA_M1_PIN), LOW) != ESP_OK) {
        is_initialized = false;
        return false;
    }
    lora_serial.begin(LORA_BAUD_RATE, SERIAL_8N1, LORA_RX_PIN, LORA_TX_PIN);
    delay(LORA_MODE_SETTLE_MS);
    is_normal_mode = lora_wait_ready();
    return is_normal_mode;
}

bool lora_send(const uint8_t *data, size_t length)
{
    if (!is_normal_mode || data == nullptr || length == 0 || length >= TX_BUFFER_SIZE) {
        return false;
    }
    for (size_t index = 0; index < length; ++index) {
        if (data[index] == '\0' || data[index] == '\n' || data[index] == '\r') {
            return false;
        }
    }
    if (!lora_wait_ready()) {
        return false;
    }
    uint8_t frame[TX_BUFFER_SIZE];
    std::memcpy(frame, data, length);
    frame[length] = '\n';
    if (lora_serial.write(frame, length + 1) != length + 1 ||
        uart_wait_tx_done(UART_NUM_1, pdMS_TO_TICKS(LORA_TX_TIMEOUT_MS)) != ESP_OK) {
        // 一部だけ送った行への追記を避ける。復旧は明示的な再初期化で行う。
        is_normal_mode = false;
        return false;
    }
    return true;
}

int lora_receive(uint8_t *buffer, size_t capacity, uint32_t timeout_ms)
{
    if (!is_normal_mode || buffer == nullptr || capacity == 0) {
        return -1;
    }
    const uint32_t start = millis();
    while (static_cast<uint32_t>(millis() - start) < timeout_ms) {
        if (received_length > 0 &&
            static_cast<uint32_t>(millis() - last_byte_at) >= LORA_PARTIAL_TIMEOUT_MS) {
            received_length = 0;
            is_discarding = true;
            return -1;
        }
        if (lora_serial.available() <= 0) {
            delay(1);
            continue;
        }
        const int value = lora_serial.read();
        if (value < 0) {
            return -1;
        }
        if (is_discarding) {
            if (value == '\n') {
                is_discarding = false;
            }
        } else if (value == '\n') {
            size_t length = received_length;
            received_length = 0;
            if (length > 0 && received_line[length - 1] == '\r') {
                --length;
            }
            if (length == 0) {
                continue;
            }
            if (length >= capacity) {
                return -1;
            }
            std::memcpy(buffer, received_line, length);
            buffer[length] = '\0';
            return static_cast<int>(length);
        } else {
            // LF込み200バイトを超えた行は、次のLFまで捨てる。
            if (received_length == RX_BUFFER_SIZE - 1) {
                received_length = 0;
                is_discarding = true;
                return -1;
            }
            received_line[received_length++] = static_cast<uint8_t>(value);
            last_byte_at = millis();
            // 埋込みNULでJSONの後半が隠れることを防ぐ。
            if (value == 0) {
                received_length = 0;
                is_discarding = true;
                return -1;
            }
        }
    }
    return 0;
}
