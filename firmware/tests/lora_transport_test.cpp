#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>
#include <vector>
#include "Arduino.h"
#include "app_config.h"
#include "pins.h"
#include "lora.h"

namespace {
uint32_t now = 0;
bool aux_high = true;
bool config_matches = true;
bool strict_mode = false;
bool short_write = false;
bool tx_timeout = false;
int levels[22]{};
std::vector<uint8_t> incoming;
size_t position = 0;
uint32_t available_at = 0;
uint32_t byte_interval = 0;
std::vector<uint8_t> transmitted;
int writes = 0;
void check(bool value, const char *message)
{
    if (!value) {
        std::fprintf(stderr, "FAIL: %s\n", message);
        std::exit(EXIT_FAILURE);
    }
}
void feed(const std::string &data, uint32_t interval = 0)
{
    incoming.assign(data.begin(), data.end());
    position = 0;
    available_at = now;
    byte_interval = interval;
}
void initialize()
{
    incoming.clear();
    position = 0;
    check(lora_init(), "Normal mode initialization");
    check(levels[LORA_M0_PIN] == LOW && levels[LORA_M1_PIN] == LOW,
          "M0/M1 must enter normal mode");
    incoming.clear();
    position = 0;
    writes = 0;
}
}
uint32_t millis() { return now; }
void delay(uint32_t ms) { now += ms; }
void digitalWrite(int pin, int level) { levels[pin] = level; }
void pinMode(int, int) {}
int digitalRead(int) { return aux_high ? HIGH : LOW; }
HardwareSerial::HardwareSerial(int port) { check(port == 1, "UART1"); }
void HardwareSerial::begin(unsigned long baud, uint32_t format, int rx, int tx)
{
    check(baud == 9600 && format == SERIAL_8N1 && rx == 20 && tx == 21, "UART wiring");
}
int HardwareSerial::available()
{
    return position < incoming.size() &&
           static_cast<uint32_t>(now - available_at) >= position * byte_interval;
}
int HardwareSerial::read() { return available() ? incoming[position++] : -1; }
size_t HardwareSerial::write(const uint8_t *data, size_t length)
{
    ++writes;
    if (levels[LORA_M0_PIN] == HIGH && levels[LORA_M1_PIN] == HIGH) {
        check(length == 3 && data[0] == 0xC1, "Startup must only read settings");
        incoming = {0xC1, data[1], data[2]};
        if (data[1] == 0) {
            incoming.insert(incoming.end(), LORA_FIELD_CONFIG,
                            LORA_FIELD_CONFIG + sizeof(LORA_FIELD_CONFIG));
            if (!config_matches) { incoming.back() ^= 1; }
        } else {
            check(data[1] == 8 && data[2] == 2, "Version/flags request");
            incoming.push_back(0x20);
            incoming.push_back(strict_mode ? 0x40 : 0x14);
        }
        position = 0;
        available_at = now;
        byte_interval = 0;
    } else {
        transmitted.assign(data, data + length);
    }
    return short_write ? length - 1 : length;
}
int uart_wait_tx_done(int port, uint32_t ticks)
{
    check(port == 1 && ticks == LORA_TX_TIMEOUT_MS, "Bounded UART completion wait");
    now += tx_timeout ? ticks : 210;
    return tx_timeout ? -1 : 0;
}
int main()
{
    uint8_t output[RX_BUFFER_SIZE]{};
    check(lora_receive(output, sizeof(output), 10) == -1, "Uninitialized receive");
    config_matches = false;
    check(!lora_init() && levels[LORA_M0_PIN] == HIGH, "Wrong settings stay in config mode");
    config_matches = true;
    strict_mode = true;
    check(!lora_init(), "Unsupported strict framing rejected");
    strict_mode = false;
    initialize();
    const uint8_t data[] = {'{', '}'};
    check(lora_send(data, sizeof(data)), "Send valid frame");
    check(transmitted == std::vector<uint8_t>({'{', '}', '\n'}), "Exactly one LF, no NUL");
    std::vector<uint8_t> maximum(199, 'a');
    check(lora_send(maximum.data(), maximum.size()) && transmitted.size() == 200,
          "199-byte payload fits");
    maximum.push_back('a');
    const int before = writes;
    check(!lora_send(maximum.data(), maximum.size()) &&
          !lora_send(nullptr, 1) && !lora_send(data, 0), "Invalid lengths rejected");
    for (uint8_t byte : {uint8_t(0), uint8_t('\n'), uint8_t('\r')}) {
        check(!lora_send(&byte, 1), "Invalid framing byte rejected");
    }
    check(writes == before, "Rejected frames must not reach UART");
    aux_high = false;
    const uint32_t start = now;
    check(!lora_send(data, 2) && now - start <= LORA_CHECK_TIMEOUT_MS, "AUX timeout");
    aux_high = true;
    short_write = true;
    check(!lora_send(data, 2), "Short write fails");
    short_write = false;
    check(!lora_send(data, 2), "No append after partial send without reinitialization");
    initialize();
    tx_timeout = true;
    check(!lora_send(data, 2), "UART completion timeout fails");
    tx_timeout = false;
    initialize();
    feed("\n\r\nfirst\r\nsecond\n", 2);
    check(lora_receive(output, sizeof(output), 100) == 5 &&
          std::strcmp(reinterpret_cast<char *>(output), "first") == 0, "Fragmented CRLF");
    check(lora_receive(output, sizeof(output), 100) == 6 &&
          std::strcmp(reinterpret_cast<char *>(output), "second") == 0, "Keep next frame");
    feed(std::string(199, 'a') + "\n" + std::string(198, 'b') + "\r\n");
    check(lora_receive(output, sizeof(output), 10) == 199, "LF frame limit");
    check(lora_receive(output, sizeof(output), 10) == 198, "CRLF frame limit");
    for (const std::string &bad : {std::string(200, 'a'), std::string(199, 'b') + "\r",
                                   std::string("a\0b", 3), std::string(4096, 'c')}) {
        feed(bad + "\nvalid\n");
        check(lora_receive(output, sizeof(output), 10) == -1, "Invalid frame rejected");
        check(lora_receive(output, sizeof(output), 10) == 5 &&
              std::strcmp(reinterpret_cast<char *>(output), "valid") == 0, "Recover at LF");
    }
    feed("partial");
    check(lora_receive(output, sizeof(output), 100) == 0, "Keep partial on short timeout");
    feed("rest\n");
    check(lora_receive(output, sizeof(output), 10) == 11, "Partial persists across calls");
    feed("partial");
    check(lora_receive(output, sizeof(output), 100) == 0, "Partial timeout setup");
    delay(LORA_PARTIAL_TIMEOUT_MS);
    feed("tail\nrecovered\n");
    check(lora_receive(output, sizeof(output), 10) == -1, "Stale partial discarded");
    check(lora_receive(output, sizeof(output), 10) == 9, "Discard through next LF");
    feed("oversized\nnext\n");
    uint8_t small[4] = {0xAA};
    check(lora_receive(small, sizeof(small), 10) == -1 && small[0] == 0xAA,
          "Small output buffer preserves contents");
    check(lora_receive(output, sizeof(output), 10) == 4, "Next frame after capacity error");
    now = UINT32_MAX - 5;
    feed("wrap\n", 2);
    check(lora_receive(output, sizeof(output), 20) == 4, "millis wraparound");
    const uint32_t waiting = now;
    check(lora_receive(output, sizeof(output), 20) == 0 && uint32_t(now - waiting) == 20,
          "Receive deadline is bounded");
    std::puts("PASS: normal LoRa startup, send framing, UART/AUX failures, receive recovery");
}
