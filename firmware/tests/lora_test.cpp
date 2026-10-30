#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <vector>
#include "Arduino.h"
#include "app_config.h"
#include "pins.h"
#include "lora.h"

namespace {
uint32_t now = 0;
uint32_t sent_at = 0;
uint32_t byte_delay = 4;
bool aux_high = true;
bool sent = false;
bool short_write = false;
bool stale_stream = false;
size_t read_index = 0;
int levels[22]{};
std::vector<uint8_t> reply;
std::vector<std::vector<uint8_t>> expected_commands;
std::vector<std::vector<uint8_t>> scripted_replies;
size_t command_index = 0;
}

void test_check(bool condition, const char *message)
{
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", message);
        std::exit(EXIT_FAILURE);
    }
}

uint32_t millis() { return now; }
void delay(uint32_t duration) { now += duration; }
void digitalWrite(int pin, int value) { levels[pin] = value; }
void pinMode(int pin, int mode)
{
    if (pin == LORA_AUX_PIN) {
        test_check(mode == INPUT_PULLDOWN, "Disconnected AUX must not float high");
    } else {
        test_check(mode == OUTPUT && levels[pin] == HIGH, "Mode pins must start high");
    }
}
int digitalRead(int pin)
{
    test_check(pin == LORA_AUX_PIN, "Only AUX is read");
    return aux_high ? HIGH : 0;
}
HardwareSerial::HardwareSerial(int port)
{
    test_check(port == 1, "Radio uses UART1, separate from USB logs");
}
void HardwareSerial::begin(unsigned long baud, uint32_t format, int rx, int tx)
{
    test_check(baud == 9600 && format == SERIAL_8N1 && rx == 20 && tx == 21,
               "Config UART must use 9600 8N1 and XIAO D7/D6");
}
int HardwareSerial::available()
{
    if (stale_stream) {
        return 1;
    }
    return sent && read_index < reply.size() &&
           static_cast<uint32_t>(now - sent_at) >= (read_index + 1) * byte_delay;
}
int HardwareSerial::read()
{
    if (stale_stream) {
        return 0;
    }
    return available() ? reply[read_index++] : -1;
}
size_t HardwareSerial::write(const uint8_t *data, size_t length)
{
    const std::vector<uint8_t> expected = expected_commands.empty()
        ? std::vector<uint8_t>{0xC1, 0x00, 0x06} : expected_commands.at(command_index);
    test_check(length == expected.size() && std::memcmp(data, expected.data(), length) == 0,
               "Command bytes and write order must match the approved configuration");
    if (!expected_commands.empty()) {
        reply = scripted_replies.at(command_index++);
    }
    test_check(levels[LORA_M0_PIN] == HIGH && levels[LORA_M1_PIN] == HIGH,
               "Read command must stay in config mode");
    sent = true;
    sent_at = now;
    read_index = 0;
    return short_write ? 0 : length;
}

int uart_wait_tx_done(int, uint32_t) { return 0; }

void test_read(const std::vector<uint8_t> &bytes, bool expected)
{
    reply = bytes;
    sent = false;
    uint8_t output[LORA_CONFIG_REGISTER_COUNT];
    std::memset(output, 0xAA, sizeof(output));
    const uint32_t start = now;
    test_check(lora_read_config(output, sizeof(output)) == expected, "Read result");
    test_check(static_cast<uint32_t>(now - start) <=
                   2 * LORA_CHECK_TIMEOUT_MS + LORA_AUX_STABLE_MS,
               "Read must have a bounded deadline");
    if (expected) {
        test_check(std::memcmp(output, bytes.data() + 3, sizeof(output)) == 0,
                   "Return raw register values without assuming defaults");
    } else {
        for (uint8_t value : output) {
            test_check(value == 0xAA, "Failed reads leave output unchanged");
        }
    }
}

void test_device_info()
{
    uint8_t info[2] = {0xAA, 0xAA};
    test_check(!lora_read_device_info(nullptr, 2), "Null device info rejected");
    test_check(!lora_read_device_info(info, 1), "Small device info buffer rejected");
    expected_commands = {{0xC1, 8, 2}};
    for (const auto &bytes : std::vector<std::vector<uint8_t>>{
             {0xC1, 8, 2, 0x21, 0x03}, {0xC1, 8, 2, 0x20},
             {0xC1, 9, 2, 0x20, 0x03}}) {
        scripted_replies = {bytes};
        command_index = 0;
        sent = false;
        std::memset(info, 0xAA, sizeof(info));
        const bool valid = bytes.size() == 5 && bytes[1] == 8;
        test_check(lora_read_device_info(info, sizeof(info)) == valid, "Device info result");
        test_check(valid ? (info[0] == 0x21 && info[1] == 3)
                         : (info[0] == 0xAA && info[1] == 0xAA),
                   "Report actual version; failure must preserve output");
    }
    expected_commands.clear();
}

void test_configure()
{
    const std::vector<uint8_t> values = {0, 1, 0x70, 1, 0, 0};
    const std::vector<uint8_t> echo = {0xC1, 0, 8, 0, 1, 0x70, 1, 0, 0, 0, 0};
    const std::vector<uint8_t> readback = {0xC1, 0, 6, 0, 1, 0x70, 1, 0, 0};
    test_check(sizeof(LORA_FIELD_CONFIG) == values.size() &&
                   std::memcmp(LORA_FIELD_CONFIG, values.data(), values.size()) == 0,
               "Settings must match address1, SF9/BW125, safe power code, CH0, transparent");
    expected_commands = {{0xC1, 8, 2},
                         {0xC0, 0, 8, 0, 1, 0x70, 1, 0, 0, 0, 0},
                         {0xC1, 0, 6}};
    const std::vector<std::vector<uint8_t>> success_replies = {
        {0xC1, 8, 2, 0x20, 3}, echo, readback};
    const auto run = [&](bool expected_result, size_t expected_count) {
        command_index = 0;
        sent = false;
        test_check(lora_apply_field_config() == expected_result, "Configure result");
        test_check(command_index == expected_count, "Stop after failure; never auto-retry writes");
    };
    scripted_replies = success_replies;
    run(true, 3);
    for (size_t i = 0; i < 3; ++i) {
        scripted_replies = success_replies;
        scripted_replies[i].clear();
        run(false, i + 1);
    }
    scripted_replies = success_replies;
    scripted_replies[0][3] = 0x28;
    run(false, 1);  // 別製品には書き込まない
    for (uint8_t flags : {0x00, 0x13, 0x14, 0x3F, 0x80, 0xBF}) {
        scripted_replies = success_replies;
        scripted_replies[0][4] = flags;
        run(true, 3);  // 実機の0x14を含め、無効な付加情報ビットを拒否しない
    }
    for (uint8_t flags : {0x40, 0x43, 0x54, 0xFF}) {
        scripted_replies = success_replies;
        scripted_replies[0][4] = flags;
        run(false, 1);  // Strict Modeが有効なら書き込まない
    }
    scripted_replies = success_replies;
    scripted_replies[1].back() = 1;
    run(false, 2);  // キーを含め書き込み応答を検査
    scripted_replies = success_replies;
    scripted_replies[2][5] = 0x68;
    run(false, 3);  // 書き込み応答が正常でも読み戻し不一致なら失敗
    expected_commands.clear();
}

int main()
{
    const std::vector<uint8_t> valid = {0xC1, 0, 6, 0, 1, 0x68, 1, 0, 0x40};
    test_read(valid, false);  // 未初期化
    aux_high = false;
    test_check(!lora_check_init(), "Low AUX must time out");
    aux_high = true;
    test_check(lora_check_init(), "High AUX permits config check");
    test_check(!lora_read_config(nullptr, 6), "Null output rejected");
    uint8_t small[5]{};
    test_check(!lora_read_config(small, sizeof(small)), "Small buffer rejected");
    test_read(valid, true);  // 分割受信
    test_read({}, false);
    test_read({0xC1, 0, 6, 0}, false);
    auto malformed = valid;
    for (size_t i = 0; i < 3; ++i) {
        malformed = valid;
        malformed[i] ^= 1;
        test_read(malformed, false);
    }
    malformed = valid;
    malformed.push_back(0xFF);
    test_read(malformed, false);
    short_write = true;
    test_read(valid, false);
    short_write = false;
    stale_stream = true;
    test_read(valid, false);
    test_check(!sent, "Persistent stale input must prevent sending");
    stale_stream = false;
    byte_delay = 200;
    test_read(valid, false);  // 部分受信で期限を延長しない
    byte_delay = 4;
    now = UINT32_MAX - 10;
    test_read(valid, true);
    now = UINT32_MAX - 10;
    test_read({}, false);
    aux_high = false;
    test_read(valid, false);
    aux_high = true;
    test_read(valid, true);  // 失敗後に再確認できる
    test_device_info();
    test_configure();
    std::puts("PASS: LoRa config read/write, verification, validation, timeouts, wraparound");
}
