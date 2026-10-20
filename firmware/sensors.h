#ifndef SENSORS_H
#define SENSORS_H

bool sensors_init();
bool sensors_read(float *soil_moisture, float *temperature, float *humidity);

#endif
