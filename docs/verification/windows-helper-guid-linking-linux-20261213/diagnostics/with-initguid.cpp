#include <initguid.h>
#include <mmdeviceapi.h>
int main() { IMMDeviceEnumerator *e = nullptr; return FAILED(CoCreateInstance(CLSID_MMDeviceEnumerator, nullptr, CLSCTX_INPROC_SERVER, IID_IMMDeviceEnumerator, reinterpret_cast<void **>(&e))); }
