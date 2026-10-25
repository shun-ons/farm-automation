#ifndef TEST_UART_H
#define TEST_UART_H
#include "gpio.h"
constexpr int UART_NUM_1 = 1;
inline uint32_t pdMS_TO_TICKS(uint32_t ms) { return ms; }
int uart_wait_tx_done(int port, uint32_t ticks);
#endif
