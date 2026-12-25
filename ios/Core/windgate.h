#ifndef WINDGATE_H
#define WINDGATE_H

#include <stdint.h>

typedef void (*windgate_event)(const char *event);

extern void WindgateStart(windgate_event callback);
extern char *WindgateCall(char *method, char *input);
extern void *WindgateFrame(char *id, int32_t offset, int32_t *size);
extern void *WindgatePreview(char *id, int32_t *size);
extern void WindgateFree(void *pointer);

#endif
