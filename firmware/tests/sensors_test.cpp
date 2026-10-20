#include <cstdio>
#include <cstdlib>

#include "app_config.h"
#include "sensors.h"

void test_check(bool condition, const char *message)
{
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", message);
        std::exit(EXIT_FAILURE);
    }
}

void test_sensors_read_before_initialization()
{
    float soil_moisture = -1.0f;
    float temperature = -1.0f;
    float humidity = -1.0f;

    test_check(!sensors_read(&soil_moisture, &temperature, &humidity),
               "Reading before initialization must fail");
    test_check(soil_moisture == -1.0f && temperature == -1.0f && humidity == -1.0f,
               "Failed reads must not modify outputs");
}

void test_sensors_read_null_output()
{
    for (int null_index = 0; null_index < 3; ++null_index) {
        float values[] = {-1.0f, -1.0f, -1.0f};
        float *outputs[] = {&values[0], &values[1], &values[2]};
        outputs[null_index] = nullptr;

        test_check(!sensors_read(outputs[0], outputs[1], outputs[2]),
                   "Each null output must be rejected");
        test_check(values[0] == -1.0f && values[1] == -1.0f && values[2] == -1.0f,
                   "Null argument failures must not partially write outputs");
    }
    test_check(!sensors_read(nullptr, nullptr, nullptr), "All null outputs must fail");
}

void test_sensors_read_dummy_values()
{
    float soil_moisture = 0.0f;
    float temperature = 0.0f;
    float humidity = 0.0f;

    test_check(sensors_read(&soil_moisture, &temperature, &humidity),
               "Initialized reads must succeed");
    test_check(soil_moisture == DUMMY_SOIL_MOISTURE, "Soil moisture must match config");
    test_check(temperature == DUMMY_TEMPERATURE, "Temperature must match config");
    test_check(humidity == DUMMY_HUMIDITY, "Humidity must match config");
}

int main()
{
    test_sensors_read_before_initialization();
    test_check(sensors_init(), "Dummy initialization must succeed");
    test_sensors_read_null_output();
    test_sensors_read_dummy_values();
    test_check(sensors_init(), "Repeated initialization must succeed");
    test_sensors_read_dummy_values();
    std::puts("PASS: sensor initialization, invalid arguments, and dummy values");
    return 0;
}
