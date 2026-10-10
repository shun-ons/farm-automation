#include <Arduino.h>

#include "app_config.h"

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
    Serial.println("INFO component=firmware event=startup");
}

void loop()
{
}
