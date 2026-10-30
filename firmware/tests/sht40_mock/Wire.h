#ifndef SHT40_MOCK_WIRE_H
#define SHT40_MOCK_WIRE_H
#include <stddef.h>
#include <stdint.h>

class TwoWire {
public:
    bool begin(int sda, int scl, uint32_t frequency);
    void setTimeOut(uint16_t timeout);
    void beginTransmission(uint8_t address);
    uint8_t endTransmission();
    size_t write(uint8_t command);
    size_t requestFrom(uint8_t address, size_t length);
    int read();
};
extern TwoWire Wire;
#endif
