#include <cstdio>
#include <cstdlib>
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
static_assert(std::is_same<decltype(server_response_t::water_required), bool>::value,
              "Water required must be bool");
static_assert(std::is_same<decltype(server_response_t::success), bool>::value,
              "Response success must be bool");
static_assert(std::is_same<decltype(server_response_t::message), char[64]>::value,
              "Response message must have capacity for 63 bytes and a terminator");

constexpr bool test_strings_equal(const char *actual, const char *expected)
{
    return *actual == *expected &&
           (*actual == '\0' || test_strings_equal(actual + 1, expected + 1));
}

static_assert(SERIAL_BAUD_RATE == 115200, "Serial baud rate must be 115200");
static_assert(test_strings_equal(DEVICE_ID, "field-node-01"),
              "Device ID must be field-node-01");
static_assert(SEND_INTERVAL_MS == 10000, "Send interval must be 10000 ms");
static_assert(RESPONSE_TIMEOUT_MS == 5000, "Response timeout must be 5000 ms");

void test_check(bool condition, const char *message)
{
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", message);
        std::exit(EXIT_FAILURE);
    }
}

void test_telemetry_zero_initialization()
{
    telemetry_t telemetry{};

    test_check(telemetry.sequence == 0, "Telemetry sequence must start at zero");
    test_check(telemetry.soil_moisture == 0.0f, "Soil moisture must start at zero");
    test_check(telemetry.temperature == 0.0f, "Temperature must start at zero");
    test_check(telemetry.humidity == 0.0f, "Humidity must start at zero");
}

void test_server_response_zero_initialization()
{
    server_response_t response{};

    test_check(response.sequence == 0, "Response sequence must start at zero");
    test_check(!response.water_required, "Watering must default to false");
    test_check(!response.success, "Response success must start as false");
    test_check(!response.has_water_required && !response.water_required,
               "Water decision must initially be absent");
    for (char character : response.message) {
        test_check(character == '\0', "Response message must be zero initialized");
    }
}

int main()
{
    test_telemetry_zero_initialization();
    test_server_response_zero_initialization();
    std::puts("PASS: config values, field types, and zero initialization");
    return 0;
}
