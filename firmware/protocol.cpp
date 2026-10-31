#include "protocol.h"

#include <cmath>
#include <cstdio>
#include <cstring>
#include <inttypes.h>
#include <cJSON.h>

#include "app_config.h"

namespace {
bool protocol_is_digit(char character)
{
    return character >= '0' && character <= '9';
}

bool protocol_json_string_valid(const char *&cursor)
{
    ++cursor;
    while (*cursor != '"') {
        const unsigned char character = static_cast<unsigned char>(*cursor);
        if (character < 0x20) {
            return false;
        }
        if (*cursor == '\\') {
            ++cursor;
            if (*cursor == '\0' || std::strchr("\"\\/bfnrtu", *cursor) == nullptr) {
                return false;
            }
            // C文字列で表現できないNULへの変換による判定のすり抜けを防ぐ。
            if (*cursor == 'u' && std::strncmp(cursor, "u0000", 5) == 0) {
                return false;
            }
            if (*cursor == 'u') {
                for (int index = 0; index < 4; ++index) {
                    ++cursor;
                    if (!(protocol_is_digit(*cursor) ||
                          (*cursor >= 'a' && *cursor <= 'f') ||
                          (*cursor >= 'A' && *cursor <= 'F'))) {
                        return false;
                    }
                }
            }
        } else if (character >= 0x80) {
            int remaining = character >= 0xC2 && character <= 0xDF ? 1 :
                            character >= 0xE0 && character <= 0xEF ? 2 :
                            character >= 0xF0 && character <= 0xF4 ? 3 : -1;
            if (remaining < 0) {
                return false;
            }
            const unsigned char next = static_cast<unsigned char>(cursor[1]);
            if ((character == 0xE0 && next < 0xA0) ||
                (character == 0xED && next >= 0xA0) ||
                (character == 0xF0 && next < 0x90) ||
                (character == 0xF4 && next >= 0x90)) {
                return false;
            }
            while (remaining-- > 0) {
                ++cursor;
                const unsigned char continuation = static_cast<unsigned char>(*cursor);
                if (continuation < 0x80 || continuation > 0xBF) {
                    return false;
                }
            }
        }
        ++cursor;
    }
    ++cursor;
    return true;
}

bool protocol_json_number_valid(const char *&cursor)
{
    if (*cursor == '-') {
        ++cursor;
    }
    if (*cursor == '0') {
        ++cursor;
    } else {
        if (!protocol_is_digit(*cursor)) {
            return false;
        }
        while (protocol_is_digit(*cursor)) {
            ++cursor;
        }
    }
    if (*cursor == '.') {
        ++cursor;
        if (!protocol_is_digit(*cursor)) {
            return false;
        }
        while (protocol_is_digit(*cursor)) {
            ++cursor;
        }
    }
    if (*cursor == 'e' || *cursor == 'E') {
        ++cursor;
        if (*cursor == '+' || *cursor == '-') {
            ++cursor;
        }
        if (!protocol_is_digit(*cursor)) {
            return false;
        }
        while (protocol_is_digit(*cursor)) {
            ++cursor;
        }
    }
    if (*cursor != '\0' && std::strchr(" \t\r\n,]}", *cursor) == nullptr) {
        return false;
    }
    return true;
}

bool protocol_json_tokens_valid(const char *payload)
{
    // cJSONが許容する制御文字・非標準の数値表現は通信入力として拒否する。
    const char *cursor = payload;
    while (*cursor != '\0') {
        if (*cursor == '"') {
            if (!protocol_json_string_valid(cursor)) {
                return false;
            }
        } else if (*cursor == '-' || protocol_is_digit(*cursor)) {
            if (!protocol_json_number_valid(cursor)) {
                return false;
            }
        } else {
            const unsigned char character = static_cast<unsigned char>(*cursor);
            if (character >= 0x80 ||
                (character < 0x20 && std::strchr("\t\r\n", *cursor) == nullptr)) {
                return false;
            }
            ++cursor;
        }
    }
    return true;
}

bool protocol_device_id_valid()
{
    const size_t length = sizeof(DEVICE_ID) - 1;
    if (length == 0 || length > 32) {
        return false;
    }
    for (size_t index = 0; index < length; ++index) {
        const char character = DEVICE_ID[index];
        if (!((character >= 'a' && character <= 'z') ||
              (character >= 'A' && character <= 'Z') ||
              (character >= '0' && character <= '9') ||
              character == '-' || character == '_')) {
            return false;
        }
    }
    return true;
}

}

bool protocol_decode_response(const char *payload, server_response_t *response)
{
    if (payload == nullptr || response == nullptr) {
        return false;
    }
    // LFを除去済みのJSONとし、終端込み200バイトの通信上限を守る。
    size_t length = 0;
    while (length < 200 && payload[length] != '\0') {
        ++length;
    }
    if (length == 0 || length >= 200 || !protocol_json_tokens_valid(payload)) {
        return false;
    }
    const char *parse_end = nullptr;
    cJSON *document = cJSON_ParseWithLengthOpts(payload, length + 1, &parse_end, true);
    if (document == nullptr) {
        return false;
    }
    const cJSON *type = cJSON_GetObjectItemCaseSensitive(document, "type");
    const cJSON *sequence = cJSON_GetObjectItemCaseSensitive(document, "sequence");
    const cJSON *status = cJSON_GetObjectItemCaseSensitive(document, "status");
    const cJSON *message = cJSON_GetObjectItemCaseSensitive(document, "message");
    const cJSON *water_required = cJSON_GetObjectItemCaseSensitive(document, "water_required");
    bool valid = cJSON_IsObject(document) && cJSON_IsString(type) &&
                 std::strcmp(type->valuestring, "ack") == 0 &&
                 cJSON_IsNumber(sequence) && std::isfinite(sequence->valuedouble) &&
                 sequence->valuedouble >= 1 && sequence->valuedouble <= UINT32_MAX &&
                 std::floor(sequence->valuedouble) == sequence->valuedouble &&
                 cJSON_IsString(status) &&
                 (std::strcmp(status->valuestring, "ok") == 0 ||
                  std::strcmp(status->valuestring, "error") == 0) &&
                 (message == nullptr || (cJSON_IsString(message) &&
                  std::strlen(message->valuestring) < sizeof(response->message))) &&
                 (water_required == nullptr || cJSON_IsBool(water_required));
    // 同名キーを複数許すと、解析側によって値の解釈が変わるため拒否する。
    for (const cJSON *item = document->child; valid && item != nullptr; item = item->next) {
        for (const cJSON *other = item->next; other != nullptr; other = other->next) {
            if (std::strcmp(item->string, other->string) == 0) {
                valid = false;
                break;
            }
        }
    }
    if (valid) {
        server_response_t decoded{};
        decoded.sequence = static_cast<uint32_t>(sequence->valuedouble);
        decoded.success = std::strcmp(status->valuestring, "ok") == 0;
        decoded.has_water_required = water_required != nullptr;
        decoded.water_required = cJSON_IsTrue(water_required);
        if (message != nullptr) {
            std::strcpy(decoded.message, message->valuestring);
        }
        *response = decoded;
    }
    cJSON_Delete(document);
    return valid;
}

bool protocol_encode_telemetry(
    const telemetry_t *telemetry, char *buffer, size_t buffer_size)
{
    if (buffer == nullptr || buffer_size == 0) {
        return false;
    }
    buffer[0] = '\0';
    if (telemetry == nullptr || telemetry->sequence == 0 || !protocol_device_id_valid()) {
        return false;
    }
    if (!std::isfinite(telemetry->soil_moisture) ||
        !std::isfinite(telemetry->temperature) || !std::isfinite(telemetry->humidity) ||
        telemetry->soil_moisture < 0.0f || telemetry->soil_moisture > SOIL_MAX_MILLIVOLTS ||
        telemetry->temperature < -30.0f || telemetry->temperature > 70.0f ||
        telemetry->humidity < 0.0f || telemetry->humidity > 100.0f) {
        return false;
    }

    const int length = std::snprintf(
        buffer, buffer_size,
        "{\"type\":\"telemetry\",\"device_id\":\"%s\",\"sequence\":%" PRIu32
        ",\"soil_moisture\":%.1f,\"temperature\":%.1f,\"humidity\":%.1f}",
        DEVICE_ID, telemetry->sequence, static_cast<double>(telemetry->soil_moisture),
        static_cast<double>(telemetry->temperature), static_cast<double>(telemetry->humidity));
    if (length < 0 || static_cast<size_t>(length) >= buffer_size ||
        static_cast<size_t>(length) >= TX_BUFFER_SIZE) {
        buffer[0] = '\0';
        return false;
    }
    return true;
}
