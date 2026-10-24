#include <Arduino.h>
#include <cstring>
#include "app_config.h"
#include "lora.h"

bool is_ready = false;
bool has_attempted = false;
char input[6]{};
size_t input_length = 0;
bool input_overflow = false;

void setup()
{
    Serial.begin(SERIAL_BAUD_RATE);
    is_ready = lora_check_init();
}

void loop()
{
    static uint32_t last_prompt_at = millis() - SEND_INTERVAL_MS;
    if (!has_attempted && static_cast<uint32_t>(millis() - last_prompt_at) >= SEND_INTERVAL_MS) {
        Serial.println("INFO component=lora event=configure_prompt command=APPLY");
        Serial.println("INFO component=lora target_registers=00,01,70,01,00,00");
        last_prompt_at = millis();
    }
    if (Serial.available() <= 0) {
        delay(1);
        return;
    }
    const char character = static_cast<char>(Serial.read());
    if (character == '\r' || character == '\n') {
        if (!has_attempted && !input_overflow && input_length == 5 &&
            std::memcmp(input, "APPLY", 5) == 0) {
            has_attempted = true;
            const bool success = is_ready && lora_apply_field_config();
            Serial.println(success
                ? "INFO component=lora event=configure_and_verify result=PASS"
                : "ERROR component=lora event=configure_and_verify result=FAIL");
            Serial.println("INFO component=lora event=finished mode=config");
        }
        input_length = 0;
        input_overflow = false;
    } else if (input_length < sizeof(input)) {
        input[input_length++] = character;
    } else {
        input_overflow = true;
    }
}
