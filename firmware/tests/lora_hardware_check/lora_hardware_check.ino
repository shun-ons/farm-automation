#include <Arduino.h>
#include "app_config.h"
#include "lora.h"

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
}

void loop()
{
    const bool ready = lora_check_init();
    Serial.print("INFO component=lora mode=config event=aux_check result=");
    Serial.print(ready ? "PASS" : "FAIL");
    Serial.print(" aux=");
    Serial.println(lora_aux_is_ready() ? "HIGH" : "LOW");

    if (ready) {
        uint8_t registers[LORA_CONFIG_REGISTER_COUNT]{};
        const bool success = lora_read_config(registers, sizeof(registers));
        Serial.print("INFO component=lora mode=config event=read_config result=");
        Serial.println(success ? "PASS" : "FAIL");
        if (success) {
            for (size_t i = 0; i < sizeof(registers); ++i) {
                Serial.print("INFO component=lora register=0x");
                Serial.print(i, HEX);
                Serial.print(" value=0x");
                if (registers[i] < 0x10) {
                    Serial.print('0');
                }
                Serial.println(registers[i], HEX);
            }
        }
        uint8_t device_info[2]{};
        const bool info_success = lora_read_device_info(device_info, sizeof(device_info));
        Serial.print("INFO component=lora mode=config event=read_device_info result=");
        Serial.println(info_success ? "PASS" : "FAIL");
        if (info_success) {
            Serial.print("INFO component=lora version=0x");
            Serial.print(device_info[0], HEX);
            Serial.print(" flags=0x");
            Serial.println(device_info[1], HEX);
        }
    }
    delay(SEND_INTERVAL_MS);
}
