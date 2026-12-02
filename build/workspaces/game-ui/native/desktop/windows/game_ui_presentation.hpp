#pragma once
#include <cstdint>
namespace gameui {
struct Presentation {bool succeeded=false,displayed=false;};
// DXGI_STATUS_OCCLUDED and other successful nonzero statuses do not prove a
// displayed surface. Only S_OK advances the runtime display/input token.
inline Presentation d3dPresentation(int32_t status) noexcept{return {status>=0,status==0};}
}
