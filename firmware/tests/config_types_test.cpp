#include <cassert>
#include <cstdio>
#include <cstring>
#include <type_traits>

#include "app_config.h"
#include "pins.h"
#include "types.h"

static_assert(std::is_same<decltype(SERIAL_BAUD_RATE), const unsigned long>::value,
              "Serial baud rate must be unsigned long");
static_assert(std::is_same<decltype(DEVICE_ID), const char[14]>::value,
              "Device ID must be a fixed character array");
static_assert(std::is_same<decltype(SEND_INTERVAL_MS), const unsigned long>::value,
              "Send interval must be unsigned long");
static_assert(std::is_same<decltype(RESPONSE_TIMEOUT_MS), const uint32_t>::value,
              "Response timeout must be uint32_t");
static_assert(std::is_same<decltype(telemetry_t::sequence), uint32_t>::value,
              "Telemetry sequence must be uint32_t");
static_assert(std::is_same<decltype(telemetry_t::soil_moisture), float>::value,
              "Soil moisture must be float");
static_assert(std::is_same<decltype(telemetry_t::temperature), float>::value,
              "Temperature must be float");
static_assert(std::is_same<decltype(telemetry_t::humidity), float>::value,
              "Humidity must be float");
static_assert(std::is_same<decltype(server_response_t::sequence), uint32_t>::value,
              "Response sequence must be uint32_t");
static_assert(std::is_same<decltype(server_response_t::success), bool>::value,
              "Response success must be bool");
static_assert(std::is_same<decltype(server_response_t::message), char[64]>::value,
              "Response message must have capacity for 63 bytes and a terminator");

void test_app_config_initial_values()
{
    assert(SERIAL_BAUD_RATE == 115200);
    assert(std::strcmp(DEVICE_ID, "field-node-01") == 0);
    assert(SEND_INTERVAL_MS == 10000);
    assert(RESPONSE_TIMEOUT_MS == 5000);
}

void test_telemetry_zero_initialization()
{
    telemetry_t telemetry{};

    assert(telemetry.sequence == 0);
    assert(telemetry.soil_moisture == 0.0f);
    assert(telemetry.temperature == 0.0f);
    assert(telemetry.humidity == 0.0f);
}

void test_server_response_zero_initialization()
{
    server_response_t response{};

    assert(response.sequence == 0);
    assert(!response.success);
    for (char character : response.message) {
        assert(character == '\0');
    }
}

int main()
{
    test_app_config_initial_values();
    test_telemetry_zero_initialization();
    test_server_response_zero_initialization();
    std::puts("PASS: config values, field types, and zero initialization");
    return 0;
}
