#ifndef TEST_ARDUINO_H
#define TEST_ARDUINO_H
#include <stddef.h>
#include <stdint.h>
constexpr int HIGH = 1;
constexpr int LOW = 0;
constexpr int OUTPUT = 1;
constexpr int INPUT_PULLDOWN = 2;
constexpr uint32_t SERIAL_8N1 = 0x800001c;
uint32_t millis();
void delay(uint32_t duration);
void digitalWrite(int pin, int value);
void pinMode(int pin, int mode);
int digitalRead(int pin);
class HardwareSerial {
public:
    explicit HardwareSerial(int port);
    void begin(unsigned long baud, uint32_t format, int rx, int tx);
    int available();
    int read();
    size_t write(const uint8_t *data, size_t length);
};
class TestSerial {
public:
    void begin(unsigned long);
    void print(const char *);
    void print(float, int);
    void print(uint32_t);
    void println(const char *);
    void println(float, int);
    void println(uint32_t);
};
extern TestSerial Serial;
#endif
