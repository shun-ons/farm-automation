#ifndef SENSORS_MOCK_ARDUINO_H
#define SENSORS_MOCK_ARDUINO_H
#include <stdint.h>
constexpr int INPUT = 1;
constexpr int ADC_11db = 3;
void pinMode(int pin, int mode);
void analogReadResolution(int bits);
void analogSetPinAttenuation(int pin, int attenuation);
uint32_t analogReadMilliVolts(int pin);
#endif
