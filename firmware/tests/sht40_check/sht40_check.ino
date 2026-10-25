#include <Arduino.h>
#include "app_config.h"
#include "sht40.h"

bool is_ready = false;

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
    is_ready = sht40_init();
}

void loop()
{
    if (!is_ready) {
        Serial.println("ERROR component=sht40 event=init result=FAIL");
        delay(SHT40_CHECK_INTERVAL_MS);
        return;
    }
    float temperature;
    float humidity;
    if (sht40_read(&temperature, &humidity)) {
        Serial.print("INFO component=sht40 mode=real temperature=");
        Serial.print(temperature, 2);
        Serial.print(" humidity=");
        Serial.println(humidity, 2);
    } else {
        Serial.println("ERROR component=sht40 event=read result=FAIL");
    }
    delay(SHT40_CHECK_INTERVAL_MS);
}
