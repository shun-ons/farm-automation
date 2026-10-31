#include <cstdio>
#include <cstdlib>
#include <cmath>
#include <limits>
#include "Arduino.h"
#include "app_config.h"
#include "pins.h"
#include "sensors.h"

namespace {
bool init_ok = true;
bool read_ok = true;
float measured_temperature = 25.47f;
float measured_humidity = 39.81f;
uint32_t measured_millivolts = 1998;
int adc_reads = 0;
void check(bool condition, const char *message)
{
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", message);
        std::exit(EXIT_FAILURE);
    }
}
void expect_failure()
{
    float soil = -1, temperature = -2, humidity = -3;
    check(!sensors_read(&soil, &temperature, &humidity), "Read must fail");
    check(soil == -1 && temperature == -2 && humidity == -3,
          "Failed read must preserve all outputs");
}
void expect_sample()
{
    float soil = -1, temperature = -2, humidity = -3;
    check(sensors_read(&soil, &temperature, &humidity), "Real sample must succeed");
    check(soil == measured_millivolts && temperature == measured_temperature &&
          humidity == measured_humidity, "Sample must contain measured values");
}
}

void pinMode(int pin, int mode)
{
    check(pin == SOIL_MOISTURE_PIN && mode == INPUT, "Soil input pin");
}
void analogReadResolution(int bits) { check(bits == 12, "ADC resolution"); }
void analogSetPinAttenuation(int pin, int attenuation)
{
    check(pin == SOIL_MOISTURE_PIN && attenuation == ADC_11db, "ADC attenuation");
}
uint32_t analogReadMilliVolts(int pin)
{
    check(pin == SOIL_MOISTURE_PIN, "ADC measurement pin");
    ++adc_reads;
    return measured_millivolts;
}
bool sht40_init() { return init_ok; }
bool sht40_read(float *temperature, float *humidity)
{
    *temperature = measured_temperature;
    *humidity = measured_humidity;
    return read_ok;
}

int main()
{
    expect_failure();
    init_ok = false;
    check(!sensors_init(), "Missing SHT40 must fail initialization");
    expect_failure();
    init_ok = true;
    check(sensors_init(), "Initialization must recover");
    for (int index = 0; index < 3; ++index) {
        float values[] = {-1, -2, -3};
        float *outputs[] = {&values[0], &values[1], &values[2]};
        outputs[index] = nullptr;
        check(!sensors_read(outputs[0], outputs[1], outputs[2]), "Null must fail");
        check(values[0] == -1 && values[1] == -2 && values[2] == -3,
              "Null must preserve outputs");
    }
    check(adc_reads == 0, "Invalid initialization/arguments must not read ADC");
    expect_sample();
    measured_millivolts = 1598;
    measured_temperature = 26.1f;
    measured_humidity = 41.2f;
    expect_sample();
    read_ok = false;
    const int previous_reads = adc_reads;
    expect_failure();
    check(adc_reads == previous_reads, "I2C failure must skip ADC and send no sample");
    read_ok = true;
    measured_millivolts = 3301;
    expect_failure();
    measured_millivolts = 1998;
    const float invalid[] = {-31, 71, std::numeric_limits<float>::quiet_NaN()};
    for (float value : invalid) {
        measured_temperature = value;
        expect_failure();
    }
    measured_temperature = 25;
    measured_humidity = 101;
    expect_failure();
    measured_humidity = 40;
    expect_sample();
    init_ok = false;
    check(!sensors_init(), "Failed reinitialization must clear ready state");
    expect_failure();
    std::puts("PASS: real samples, ADC setup, I2C failure, bounds and output preservation");
}
