#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <limits>

#include "app_config.h"
#include "protocol.h"

static_assert(TX_BUFFER_SIZE == 200, "Frame limit including LF must be 200 bytes");

void test_check(bool condition, const char *message)
{
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", message);
        std::exit(EXIT_FAILURE);
    }
}

void test_protocol_encode_valid()
{
    const telemetry_t telemetry{1, 35.2f, 25.0f, 60.0f};
    char buffer[TX_BUFFER_SIZE];
    test_check(protocol_encode_telemetry(&telemetry, buffer, sizeof(buffer)),
               "Valid telemetry must encode");
    test_check(std::strcmp(buffer,
               "{\"type\":\"telemetry\",\"device_id\":\"field-node-01\",\"sequence\":1,"
               "\"soil_moisture\":35.2,\"temperature\":25.0,\"humidity\":60.0}") == 0,
               "JSON must match the communication format");
    test_check(std::strlen(buffer) + 1 <= 200, "JSON plus LF must fit the frame");
    test_check(std::strchr(buffer, '\n') == nullptr, "Encoder must not append LF");
}

void test_protocol_encode_capacity()
{
    const telemetry_t telemetry{1, 35.2f, 25.0f, 60.0f};
    char buffer[TX_BUFFER_SIZE];
    test_check(protocol_encode_telemetry(&telemetry, buffer, sizeof(buffer)),
               "Capacity reference must encode");
    const size_t required = std::strlen(buffer) + 1;
    test_check(protocol_encode_telemetry(&telemetry, buffer, required),
               "Exact capacity including terminator must succeed");
    for (size_t capacity = 1; capacity < required; ++capacity) {
        std::memset(buffer, 'X', sizeof(buffer));
        test_check(!protocol_encode_telemetry(&telemetry, buffer, capacity),
                   "Insufficient capacity must fail");
        test_check(buffer[0] == '\0', "Partial JSON must be cleared");
        test_check(buffer[capacity] == 'X', "Writes must stay inside the buffer");
    }
    buffer[0] = 'X';
    test_check(!protocol_encode_telemetry(&telemetry, buffer, 0), "Zero capacity must fail");
    test_check(buffer[0] == 'X', "Zero capacity must not write");
    test_check(!protocol_encode_telemetry(&telemetry, nullptr, sizeof(buffer)),
               "Null buffer must fail");
    test_check(!protocol_encode_telemetry(nullptr, buffer, sizeof(buffer)),
               "Null telemetry must fail");
    test_check(buffer[0] == '\0', "Null telemetry must clear output");
}

void test_protocol_encode_boundaries()
{
    char buffer[TX_BUFFER_SIZE];
    const telemetry_t minimum{1, 0.0f, -30.0f, 0.0f};
    const telemetry_t maximum{UINT32_MAX, 100.0f, 70.0f, 100.0f};
    test_check(protocol_encode_telemetry(&minimum, buffer, sizeof(buffer)),
               "Minimum measurements must succeed");
    test_check(std::strstr(buffer, "\"temperature\":-30.0") != nullptr,
               "Negative temperature must encode");
    test_check(protocol_encode_telemetry(&maximum, buffer, sizeof(buffer)),
               "Maximum measurements and sequence must succeed");
    test_check(std::strstr(buffer, "\"sequence\":4294967295") != nullptr,
               "Maximum sequence must retain all digits");
    const telemetry_t rounded{2, 35.26f, -12.34f, 60.04f};
    test_check(protocol_encode_telemetry(&rounded, buffer, sizeof(buffer)),
               "Fractional measurements must encode");
    test_check(std::strstr(buffer,
               "\"soil_moisture\":35.3,\"temperature\":-12.3,\"humidity\":60.0") != nullptr,
               "Measurements must round to one decimal place");
}

void test_protocol_encode_invalid_values()
{
    const float invalid[] = {
        std::numeric_limits<float>::quiet_NaN(),
        std::numeric_limits<float>::infinity(),
        -std::numeric_limits<float>::infinity()
    };
    char buffer[TX_BUFFER_SIZE];
    telemetry_t telemetry{0, 35.2f, 25.0f, 60.0f};
    test_check(!protocol_encode_telemetry(&telemetry, buffer, sizeof(buffer)),
               "Sequence zero must fail");
    for (int field = 0; field < 3; ++field) {
        const float minimum = field == 1 ? -30.0f : 0.0f;
        const float maximum = field == 1 ? 70.0f : 100.0f;
        const float values[] = {minimum - 0.01f, maximum + 0.01f,
                                invalid[0], invalid[1], invalid[2]};
        for (float value : values) {
            telemetry = telemetry_t{1, 35.2f, 25.0f, 60.0f};
            float *fields[] = {&telemetry.soil_moisture, &telemetry.temperature,
                               &telemetry.humidity};
            *fields[field] = value;
            buffer[0] = 'X';
            test_check(!protocol_encode_telemetry(&telemetry, buffer, sizeof(buffer)),
                       "Out of range and nonfinite measurements must fail");
            test_check(buffer[0] == '\0', "Invalid values must clear output");
        }
    }
}

int main()
{
    test_protocol_encode_valid();
    test_protocol_encode_capacity();
    test_protocol_encode_boundaries();
    test_protocol_encode_invalid_values();
    std::puts("PASS: telemetry JSON, capacity, rounding, and invalid values");
    return 0;
}
