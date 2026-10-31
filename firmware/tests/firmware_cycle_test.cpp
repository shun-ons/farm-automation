#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>
#include <vector>
#include "Arduino.h"
#include "../firmware.ino"

namespace {
uint32_t now = 0;
uint32_t receive_start = 0;
bool sensor_ok = true;
bool radio_ok = true;
bool send_ok = true;
int sends = 0;
int receives = 0;
std::string logs;
struct frame_t { uint32_t at; const char *payload; int result; };
std::vector<frame_t> frames;
size_t next_frame = 0;
void check(bool value, const char *message)
{
    if (!value) { std::fprintf(stderr, "FAIL: %s\n", message); std::exit(EXIT_FAILURE); }
}
void prepare(std::vector<frame_t> input)
{
    frames = input;
    next_frame = 0;
    logs.clear();
    receive_start = now;
    receives = 0;
}
}
TestSerial Serial;
uint32_t millis() { return now; }
void delay(uint32_t ms) { now += ms; }
void TestSerial::begin(unsigned long) {}
void TestSerial::print(const char *s) { logs += s; }
void TestSerial::print(float, int) {}
void TestSerial::print(uint32_t n) { logs += std::to_string(n); }
void TestSerial::println(const char *s) { logs += s; logs += '\n'; }
void TestSerial::println(float, int) { logs += '\n'; }
void TestSerial::println(uint32_t n) { print(n); logs += '\n'; }
bool sensors_init() { return sensor_ok; }
bool sensors_read(float *soil, float *temp, float *humidity)
{
    *soil = 1998.0f; *temp = 25; *humidity = 60; return sensor_ok;
}
bool lora_init() { return radio_ok; }
bool lora_send(const uint8_t *, size_t)
{
    ++sends;
    now += 210;
    receive_start = now;
    return send_ok;
}
int lora_receive(uint8_t *output, size_t capacity, uint32_t timeout)
{
    ++receives;
    const uint32_t elapsed = now - receive_start;
    if (next_frame == frames.size() || frames[next_frame].at >= elapsed + timeout) {
        now += timeout;
        return 0;
    }
    const frame_t frame = frames[next_frame++];
    if (frame.at > elapsed) { now += frame.at - elapsed; }
    if (frame.result < 0) { return -1; }
    check(std::strlen(frame.payload) < capacity, "Mock frame fits output");
    std::strcpy(reinterpret_cast<char *>(output), frame.payload);
    return static_cast<int>(std::strlen(frame.payload));
}
// JSON parsing itself is covered by protocol_test.cpp; this test isolates cycle control.
bool protocol_decode_response(const char *payload, server_response_t *response)
{
    if (std::strcmp(payload, "invalid") == 0) { return false; }
    response->sequence = std::strcmp(payload, "wrong") == 0 ? 2 : 1;
    response->success = std::strcmp(payload, "error") != 0 &&
                        std::strcmp(payload, "error_message") != 0;
    response->has_water_required = std::strcmp(payload, "water_true") == 0 ||
                                   std::strcmp(payload, "water_false") == 0;
    response->water_required = std::strcmp(payload, "water_true") == 0;
    if (std::strcmp(payload, "message") == 0) {
        std::strcpy(response->message, "Water Required");
    } else if (std::strcmp(payload, "error_message") == 0) {
        std::strcpy(response->message, "invalid telemetry");
    }
    return true;
}
bool protocol_encode_telemetry(const telemetry_t *, char *buffer, size_t capacity)
{
    check(capacity >= 3, "Transmit buffer capacity");
    std::strcpy(buffer, "{}");
    return true;
}
int main()
{
    prepare({{100, "invalid", 1}, {200, "wrong", 1}, {300, "", -1}, {400, "ok", 1}});
    firmware_wait_response(1);
    check(now == 400 && receives == 4 && logs.find("status=ok") != std::string::npos &&
          logs.find("ack_timeout") == std::string::npos, "Ignore invalid/mismatched frames");
    check(logs.find("status=ok\n") != std::string::npos &&
          logs.find(" message=") == std::string::npos, "Missing message keeps existing log");
    check(logs.find("water_required=") == std::string::npos,
          "Missing water decision must not be displayed as false");
    prepare({{100, "water_false", 1}});
    firmware_wait_response(1);
    check(logs.find("status=ok water_required=false\n") != std::string::npos,
          "Display false water decision without a message");
    prepare({{100, "water_true", 1}});
    firmware_wait_response(1);
    check(logs.find("status=ok water_required=true\n") != std::string::npos,
          "Display true water decision without a message");
    prepare({{100, "message", 1}});
    firmware_wait_response(1);
    check(logs.find("event=ack sequence=1 status=ok message=Water Required\n") !=
          std::string::npos && receives == 1, "Display ACK message with its sequence/status");
    prepare({{100, "error_message", 1}});
    firmware_wait_response(1);
    check(logs.find("status=error message=invalid telemetry\n") != std::string::npos &&
          receives == 1, "Display error ACK message without retry");
    prepare({{100, "error", 1}, {200, "ok", 1}});
    firmware_wait_response(1);
    check(now - receive_start == 100 && receives == 1 &&
          logs.find("status=error") != std::string::npos, "Error ACK stops waiting, no retry");
    now = UINT32_MAX - 100;
    prepare({{1000, "wrong", 1}, {2000, "invalid", 1}, {4999, "wrong", 1}, {5001, "ok", 1}});
    firmware_wait_response(1);
    check(uint32_t(now - receive_start) == RESPONSE_TIMEOUT_MS &&
          logs.find("ack_timeout") != std::string::npos, "Deadline never extends, even on wrap");
    prepare({{100, "ok", 1}});
    setup();
    sequence_number = 0;
    const uint32_t start = now;
    loop();
    check(sequence_number == 1 && sends == 1 && uint32_t(now - start) == 210 + 100 + 10000,
          "Wait starts after UART completion; ten second pause follows ACK");
    sensor_ok = false;
    const int sent_before = sends;
    loop();
    check(sequence_number == 1 && sends == sent_before, "Failed sensor does not advance or send");
    sensor_ok = true;
    send_ok = false;
    receives = 0;
    sequence_number = UINT32_MAX;
    loop();
    check(sequence_number == 1 && receives == 0 && sends == sent_before + 1,
          "Sequence wraps to one; failed send has no ACK wait or retry");
    radio_ok = false;
    setup();
    loop();
    check(sends == sent_before + 1, "Initialization failure prevents sending");
    std::puts("PASS: ACK filtering, fixed deadline, error ACK, cycle timing, failures, sequence wrap");
}
