#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <Wire.h>

#include "app_config.h"
#include "pins.h"
#include "sht40.h"

TwoWire Wire;
bool begin_result = true;
uint8_t transmission_result = 0;
size_t write_result = 1;
size_t received_length = 6;
int read_failure_index = -1;
size_t read_index = 0;
unsigned long waited_ms = 0;
uint8_t sample[] = {0xBE, 0xEF, 0x92, 0xBE, 0xEF, 0x92};

void test_check(bool condition, const char *message)
{
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", message);
        std::exit(EXIT_FAILURE);
    }
}

bool TwoWire::begin(int sda, int scl, uint32_t frequency)
{
    test_check(sda == SHT40_SDA_PIN && scl == SHT40_SCL_PIN, "I2C pins");
    test_check(frequency == 100000, "I2C frequency");
    return begin_result;
}
void TwoWire::setTimeOut(uint16_t timeout) { test_check(timeout == 50, "I2C timeout"); }
void TwoWire::beginTransmission(uint8_t address)
{
    test_check(address == 0x44, "Sensor address");
}
uint8_t TwoWire::endTransmission() { return transmission_result; }
size_t TwoWire::write(uint8_t command)
{
    test_check(command == 0xFD, "High precision measurement without heater");
    return write_result;
}
size_t TwoWire::requestFrom(uint8_t address, size_t length)
{
    test_check(address == 0x44 && length == 6, "Six-byte measurement request");
    test_check(waited_ms >= 10, "Conversion wait");
    read_index = 0;
    return received_length;
}
int TwoWire::read()
{
    if (static_cast<int>(read_index) == read_failure_index || read_index >= sizeof(sample)) {
        return -1;
    }
    return sample[read_index++];
}
void delay(unsigned long milliseconds) { waited_ms += milliseconds; }

void test_read_failure()
{
    float temperature = -999;
    float humidity = -999;
    test_check(!sht40_read(&temperature, &humidity), "Invalid read must fail");
    test_check(temperature == -999 && humidity == -999, "Failure preserves both outputs");
}

int main()
{
    test_read_failure();
    begin_result = false;
    test_check(!sht40_init(), "Bus initialization failure");
    test_read_failure();
    begin_result = true;
    transmission_result = 2;
    test_check(!sht40_init(), "Sensor NACK during initialization");
    transmission_result = 0;
    test_check(sht40_init(), "Successful initialization");

    float temperature = -999;
    float humidity = -999;
    test_check(!sht40_read(nullptr, &humidity), "Null temperature");
    test_check(!sht40_read(&temperature, nullptr), "Null humidity");
    test_check(temperature == -999 && humidity == -999, "Null failures preserve outputs");
    waited_ms = 0;
    test_check(sht40_read(&temperature, &humidity), "Datasheet CRC example BEEF/92");
    test_check(std::fabs(temperature - 85.52f) < 0.02f, "Temperature conversion");
    test_check(std::fabs(humidity - 87.23f) < 0.02f, "Humidity conversion");

    transmission_result = 2;
    test_read_failure();
    transmission_result = 0;
    write_result = 0;
    test_read_failure();
    write_result = 1;
    for (size_t length = 0; length < 6; ++length) {
        received_length = length;
        test_read_failure();
    }
    received_length = 6;
    read_failure_index = 4;
    test_read_failure();
    read_failure_index = -1;
    for (size_t index = 0; index < sizeof(sample); ++index) {
        sample[index] ^= 1;
        test_read_failure();
        sample[index] ^= 1;
    }

    const uint8_t minimum[] = {0, 0, 0x81, 0, 0, 0x81};
    std::memcpy(sample, minimum, sizeof(sample));
    test_check(sht40_read(&temperature, &humidity), "Minimum raw values");
    test_check(temperature == -45.0f && humidity == 0.0f, "Lower humidity clamp");
    const uint8_t maximum[] = {0xFF, 0xFF, 0xAC, 0xFF, 0xFF, 0xAC};
    std::memcpy(sample, maximum, sizeof(sample));
    test_check(sht40_read(&temperature, &humidity), "Maximum raw values");
    test_check(temperature == 130.0f && humidity == 100.0f, "Upper humidity clamp");
    transmission_result = 2;
    test_check(!sht40_init(), "Failed reinitialization");
    transmission_result = 0;
    test_read_failure();
    std::puts("PASS: SHT40 initialization, conversion, CRC, I2C errors and output preservation");
}
