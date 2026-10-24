#ifndef TEST_GPIO_H
#define TEST_GPIO_H
#include "Arduino.h"
using gpio_num_t = int;
constexpr int ESP_OK = 0;
inline int gpio_set_level(gpio_num_t pin, uint32_t level)
{
    digitalWrite(pin, level);
    return ESP_OK;
}
#endif
