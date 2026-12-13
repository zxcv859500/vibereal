// LLVM-MinGW's uuid import library does not define every MMDevice API GUID.
// Instantiate the declarations once for the native Studio helper.
#include <initguid.h>
#include <mmdeviceapi.h>
