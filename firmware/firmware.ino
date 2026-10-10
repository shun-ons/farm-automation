#include <Arduino.h>

#include "app_config.h"
#include "pins.h"
#include "types.h"

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
    Serial.println("INFO component=firmware event=startup");
}

void loop()
{
}
