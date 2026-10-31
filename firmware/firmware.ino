#include <Arduino.h>
#include <cstring>

#include "app_config.h"
#include "pins.h"
#include "lora.h"
#include "protocol.h"
#include "sensors.h"
#include "types.h"

bool is_initialized = false;
uint32_t sequence_number = 0;

void firmware_wait_response(uint32_t sequence)
{
    const uint32_t start = millis();
    uint8_t buffer[RX_BUFFER_SIZE];
    while (true) {
        const uint32_t elapsed = static_cast<uint32_t>(millis() - start);
        if (elapsed >= RESPONSE_TIMEOUT_MS) {
            break;
        }
        const uint32_t remaining = RESPONSE_TIMEOUT_MS - elapsed;
        const int length = lora_receive(buffer, sizeof(buffer), remaining);
        if (length < 0) {
            Serial.println("WARN component=lora event=receive_failed_or_line_discarded");
            delay(1);
            continue;
        }
        if (length == 0) {
            break;
        }
        server_response_t response{};
        if (!protocol_decode_response(reinterpret_cast<const char *>(buffer), &response)) {
            Serial.println("WARN component=protocol event=invalid_ack");
            continue;
        }
        if (response.sequence != sequence) {
            Serial.println("WARN component=protocol event=sequence_mismatch");
            continue;
        }
        Serial.print("INFO component=lora event=ack sequence=");
        Serial.print(sequence);
        Serial.print(" status=");
        Serial.print(response.success ? "ok" : "error");
        if (response.has_water_required) {
            Serial.print(" water_required=");
            Serial.print(response.water_required ? "true" : "false");
        }
        if (response.message[0] != '\0') {
            Serial.print(" message=");
            Serial.print(response.message);
        }
        Serial.println("");
        return;
    }
    Serial.print("WARN component=lora event=ack_timeout sequence=");
    Serial.println(sequence);
}

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
    Serial.println("INFO component=firmware event=startup");
    is_initialized = sensors_init();
    if (!is_initialized) {
        Serial.println("ERROR component=sensors mode=real event=init_failed");
        return;
    }
    is_initialized = lora_init();
    Serial.println(is_initialized ? "INFO component=lora event=init result=PASS"
                                  : "ERROR component=lora event=init result=FAIL");
}

void loop()
{
    if (!is_initialized) {
        delay(SEND_INTERVAL_MS);
        return;
    }

    telemetry_t telemetry{};
    if (!sensors_read(&telemetry.soil_moisture, &telemetry.temperature,
                      &telemetry.humidity)) {
        Serial.println("ERROR component=sensors mode=real event=read_failed");
        delay(SEND_INTERVAL_MS);
        return;
    }

    Serial.print("INFO component=sensors mode=real soil_moisture=");
    Serial.print(telemetry.soil_moisture, 1);
    Serial.print(" temperature=");
    Serial.print(telemetry.temperature, 1);
    Serial.print(" humidity=");
    Serial.println(telemetry.humidity, 1);

    sequence_number = sequence_number == UINT32_MAX ? 1 : sequence_number + 1;
    telemetry.sequence = sequence_number;
    char tx_buffer[TX_BUFFER_SIZE];
    if (!protocol_encode_telemetry(&telemetry, tx_buffer, sizeof(tx_buffer))) {
        Serial.println("ERROR component=protocol event=encode_failed");
        delay(SEND_INTERVAL_MS);
        return;
    }

    Serial.print("INFO component=protocol mode=real event=encoded payload=");
    Serial.println(tx_buffer);

    if (!lora_send(reinterpret_cast<const uint8_t *>(tx_buffer), std::strlen(tx_buffer))) {
        Serial.println("ERROR component=lora event=send_failed");
        delay(SEND_INTERVAL_MS);
        return;
    }
    firmware_wait_response(sequence_number);

    delay(SEND_INTERVAL_MS);
}
