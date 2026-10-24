#include <Arduino.h>

#include "app_config.h"
#include "pins.h"
#include "protocol.h"
#include "sensors.h"
#include "types.h"

bool is_initialized = false;
uint32_t sequence_number = 0;

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
    Serial.println("INFO component=firmware event=startup");
    is_initialized = sensors_init();
    if (!is_initialized) {
        Serial.println("ERROR component=sensors mode=dummy event=init_failed");
    }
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
        Serial.println("ERROR component=sensors mode=dummy event=read_failed");
        delay(SEND_INTERVAL_MS);
        return;
    }

    Serial.print("INFO component=sensors mode=dummy soil_moisture=");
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

    Serial.print("INFO component=protocol mode=dummy event=encoded payload=");
    Serial.println(tx_buffer);

    delay(SEND_INTERVAL_MS);
}
