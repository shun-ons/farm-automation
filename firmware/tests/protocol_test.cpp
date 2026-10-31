#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <limits>
#include <string>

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
    const telemetry_t telemetry{1, 1998.0f, 25.0f, 60.0f};
    char buffer[TX_BUFFER_SIZE];
    test_check(protocol_encode_telemetry(&telemetry, buffer, sizeof(buffer)),
               "Valid telemetry must encode");
    test_check(std::strcmp(buffer,
               "{\"type\":\"telemetry\",\"device_id\":\"field-node-01\",\"sequence\":1,"
               "\"soil_moisture\":1998.0,\"temperature\":25.0,\"humidity\":60.0}") == 0,
               "JSON must match the communication format");
    test_check(std::strlen(buffer) + 1 <= 200, "JSON plus LF must fit the frame");
    test_check(std::strchr(buffer, '\n') == nullptr, "Encoder must not append LF");
}

void test_protocol_encode_capacity()
{
    const telemetry_t telemetry{1, 1998.0f, 25.0f, 60.0f};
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
    const telemetry_t maximum{UINT32_MAX, SOIL_MAX_MILLIVOLTS, 70.0f, 100.0f};
    test_check(protocol_encode_telemetry(&minimum, buffer, sizeof(buffer)),
               "Minimum measurements must succeed");
    test_check(std::strstr(buffer, "\"temperature\":-30.0") != nullptr,
               "Negative temperature must encode");
    test_check(protocol_encode_telemetry(&maximum, buffer, sizeof(buffer)),
               "Maximum measurements and sequence must succeed");
    test_check(std::strstr(buffer, "\"sequence\":4294967295") != nullptr,
               "Maximum sequence must retain all digits");
    const telemetry_t rounded{2, 1998.26f, -12.34f, 60.04f};
    test_check(protocol_encode_telemetry(&rounded, buffer, sizeof(buffer)),
               "Fractional measurements must encode");
    test_check(std::strstr(buffer,
               "\"soil_moisture\":1998.3,\"temperature\":-12.3,\"humidity\":60.0") != nullptr,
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
    telemetry_t telemetry{0, 1998.0f, 25.0f, 60.0f};
    test_check(!protocol_encode_telemetry(&telemetry, buffer, sizeof(buffer)),
               "Sequence zero must fail");
    for (int field = 0; field < 3; ++field) {
        const float minimum = field == 1 ? -30.0f : 0.0f;
        const float maximum = field == 0 ? SOIL_MAX_MILLIVOLTS : field == 1 ? 70.0f : 100.0f;
        const float values[] = {minimum - 0.01f, maximum + 0.01f,
                                invalid[0], invalid[1], invalid[2]};
        for (float value : values) {
            telemetry = telemetry_t{1, 1998.0f, 25.0f, 60.0f};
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

void test_protocol_decode_valid_ack()
{
    server_response_t response{99, false, "old message", false, false};
    test_check(protocol_decode_response(
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\"}", &response),
        "Valid ok ACK must decode");
    test_check(response.sequence == 1 && response.success && response.message[0] == '\0',
               "Missing message must clear the old message");
    test_check(protocol_decode_response(
        " { \"status\":\"error\", \"message\":\"invalid telemetry\","
        "\"sequence\":4294967295, \"type\":\"ack\" } ", &response),
        "Error ACK with reordered fields must decode");
    test_check(response.sequence == UINT32_MAX && !response.success &&
               std::strcmp(response.message, "invalid telemetry") == 0,
               "Error status must decode as success=false");
    test_check(protocol_decode_response(
        "{\"type\":\"a\\u0063k\",\"sequence\":42,\"status\":\"ok\","
        "\"message\":\"\\u6e29\\u5ea6\\n\\\"\\\\\",\"extra\":[true,null,{}]}", &response),
        "Unicode, escapes, and unknown fields must decode");
    test_check(response.sequence == 42 && response.success &&
               std::strcmp(response.message, "温度\n\"\\") == 0,
               "Escapes must decode to UTF-8 text");
}

void test_protocol_decode_water_required()
{
    server_response_t response{};
    test_check(protocol_decode_response(
        R"({"type":"ack","sequence":14,"status":"ok","water_required":false})",
        &response), "Peer false ACK must decode without message");
    test_check(response.sequence == 14 && response.success &&
               response.has_water_required && !response.water_required &&
               response.message[0] == '\0', "False must differ from a missing decision");
    test_check(protocol_decode_response(
        R"({"type":"ack","sequence":15,"status":"ok","water_required":true})",
        &response), "True ACK must decode");
    test_check(response.has_water_required && response.water_required, "Retain true decision");
    const char *invalid[] = {"null", "0", "1", "\"false\"", "[]", "{}"};
    for (const char *value : invalid) {
        const std::string payload =
            std::string(R"({"type":"ack","sequence":16,"status":"ok","water_required":)") +
            value + "}";
        test_check(!protocol_decode_response(payload.c_str(), &response),
                   "Water decision must be a JSON boolean");
        test_check(response.sequence == 15 && response.has_water_required &&
                   response.water_required, "Invalid decision must preserve previous response");
    }
    test_check(!protocol_decode_response(
        R"({"type":"ack","sequence":16,"status":"ok","water_required":true,"water_required":false})",
        &response), "Duplicate water decisions must fail");
    test_check(protocol_decode_response(
        R"({"type":"ack","sequence":17,"status":"ok"})", &response),
        "Legacy ACK must still decode");
    test_check(!response.has_water_required && !response.water_required,
               "Missing decision must clear previous decision and presence flag");
}

void test_protocol_decode_invalid_ack()
{
    const char *invalid[] = {
        "", "null", "[]", "true", "{}", "{", "{\"type\":\"ack\",}",
        "{\"sequence\":1,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":1}",
        "{\"type\":\"telemetry\",\"sequence\":1,\"status\":\"ok\"}",
        "{\"type\":null,\"sequence\":1,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":\"1\",\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":true,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":null,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":0,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":-1,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":1.5,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":4294967296,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":1e999,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":01,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":1.,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":1e,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"OK\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":false}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":null}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":42}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\"}garbage",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\"}{}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"status\":\"error\"}",
        "{\"type\":\"ack\\u0000other\",\"sequence\":1,\"status\":\"ok\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"bad\nline\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"\\q\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"\\uD800\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"\xC0\x80\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"\xED\xA0\x80\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"\xF4\x90\x80\x80\"}",
        "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"\xE3"
    };
    for (const char *payload : invalid) {
        server_response_t response{99, true, "unchanged", false, false};
        test_check(!protocol_decode_response(payload, &response), "Invalid ACK must fail");
        test_check(response.sequence == 99 && response.success &&
                   std::strcmp(response.message, "unchanged") == 0,
                   "Failed decoding must not modify the response");
    }
    server_response_t response{};
    test_check(!protocol_decode_response(nullptr, &response), "Null payload must fail");
    test_check(!protocol_decode_response("{}", nullptr), "Null response must fail");
}

void test_protocol_decode_unicode_escape_validation()
{
    const char *invalid_escapes[] = {
        R"(\uZZZZ)", R"(\ug000)", R"(\u0g00)", R"(\u00g0)", R"(\u000g)",
        R"(\u)", R"(\u1)", R"(\u12)", R"(\u123)"
    };
    const std::string prefix = R"({"type":"ack","sequence":1,"status":"ok)";
    for (const char *escape : invalid_escapes) {
        const std::string payload = prefix + escape + R"(error"})";
        server_response_t response{99, false, "unchanged", false, false};
        test_check(!protocol_decode_response(payload.c_str(), &response),
                   "Malformed Unicode escape must not turn status into ok");
        test_check(response.sequence == 99 && !response.success &&
                       std::strcmp(response.message, "unchanged") == 0,
                   "Malformed Unicode escape must preserve response");
        test_check(!protocol_decode_response((prefix + escape).c_str(), &response),
                   "Truncated Unicode escape must fail without reading past the input");
    }
    server_response_t response{};
    test_check(protocol_decode_response(
        R"({"type":"ack","sequence":1,"status":"ok","message":"\u00Af\u00aF\uD83D\uDE00\\uZZZZ"})",
        &response), "Valid hex cases, surrogate pairs, and escaped backslashes must decode");
    test_check(response.success && std::strcmp(response.message, "¯¯😀\\uZZZZ") == 0,
               "Valid Unicode and literal backslash text must retain their meaning");
}

void test_protocol_decode_message_capacity()
{
    const std::string prefix = "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\",\"message\":\"";
    server_response_t response{};
    test_check(protocol_decode_response((prefix + std::string(63, 'a') + "\"}").c_str(),
                                        &response), "63-byte message must fit");
    test_check(std::strlen(response.message) == 63 && response.message[63] == '\0',
               "Message must be terminated");
    test_check(!protocol_decode_response((prefix + std::string(64, 'a') + "\"}").c_str(),
                                         &response), "64-byte message must fail");
    std::string unicode_message;
    for (int index = 0; index < 21; ++index) {
        unicode_message += "温";
    }
    test_check(protocol_decode_response((prefix + unicode_message + "\"}").c_str(), &response),
               "UTF-8 message capacity must use bytes");
    test_check(!protocol_decode_response((prefix + unicode_message + "a\"}").c_str(), &response),
               "UTF-8 message exceeding byte capacity must fail");
    const std::string ack = "{\"type\":\"ack\",\"sequence\":1,\"status\":\"ok\"}";
    test_check(protocol_decode_response((ack + std::string(199 - ack.size(), ' ')).c_str(),
                                        &response), "199-byte JSON must fit with LF");
    test_check(!protocol_decode_response((ack + std::string(200 - ack.size(), ' ')).c_str(),
                                         &response), "200-byte JSON leaves no space for LF");
}

int main()
{
    test_protocol_encode_valid();
    test_protocol_encode_capacity();
    test_protocol_encode_boundaries();
    test_protocol_encode_invalid_values();
    test_protocol_decode_valid_ack();
    test_protocol_decode_water_required();
    test_protocol_decode_invalid_ack();
    test_protocol_decode_unicode_escape_validation();
    test_protocol_decode_message_capacity();
    std::puts("PASS: telemetry encoding and ACK decoding, invalid inputs, and capacities");
    return 0;
}
