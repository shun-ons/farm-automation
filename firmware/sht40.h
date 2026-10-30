#ifndef SHT40_H
#define SHT40_H

bool sht40_init();
bool sht40_read(float *temperature, float *humidity);

#endif
