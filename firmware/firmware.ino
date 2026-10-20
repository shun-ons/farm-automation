#include <Arduino.h>

#include "app_config.h"
#include "pins.h"
#include "sensors.h"
#include "types.h"

bool is_initialized = false;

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

    delay(SEND_INTERVAL_MS);
}
