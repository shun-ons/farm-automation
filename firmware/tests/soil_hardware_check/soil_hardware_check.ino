#include <Arduino.h>
#include "app_config.h"
#include "pins.h"

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
    pinMode(SOIL_MOISTURE_PIN, INPUT);
    analogReadResolution(SOIL_ADC_RESOLUTION_BITS);
    analogSetPinAttenuation(SOIL_MOISTURE_PIN, ADC_11db);
}

void loop()
{
    const uint16_t raw = analogRead(SOIL_MOISTURE_PIN);
    const uint32_t millivolts = analogReadMilliVolts(SOIL_MOISTURE_PIN);
    Serial.print("INFO component=soil mode=real event=sample raw=");
    Serial.print(raw);
    Serial.print(" millivolts=");
    Serial.println(millivolts);
    delay(SOIL_CHECK_INTERVAL_MS);
}
