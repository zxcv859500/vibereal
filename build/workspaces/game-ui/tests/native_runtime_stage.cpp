#include "../native/desktop/windows/runtime_stage.hpp"
#include <iostream>
#include <stdexcept>
using namespace runtimegpu;
static unsigned checks=0;
static void check(bool value){++checks;if(!value)throw std::runtime_error("GPU completion gate check failed");}
int main(){
 StageGate gate;unsigned allocations=0;auto ticket=gate.begin(10);
 auto advance=[&](uint64_t token,Query query,uint64_t now){auto p=gate.poll(token,query,now);if(p==Poll::Ready)++allocations;return p;};
 for(uint64_t now=10;now<500;++now)check(advance(ticket,Query::Pending,now)==Poll::Waiting);
 check(allocations==0);check(advance(ticket,Query::Complete,501)==Poll::Ready);check(allocations==1);
 check(advance(ticket,Query::Complete,502)==Poll::Ignore);check(allocations==1);
 ticket=gate.begin(600);gate.cancel();check(advance(ticket,Query::Complete,601)==Poll::Ignore);check(allocations==1);
 ticket=gate.begin(700);auto newer=gate.begin(701);check(advance(ticket,Query::Complete,702)==Poll::Ignore);check(advance(newer,Query::Pending,703)==Poll::Waiting);
 check(advance(newer,Query::Failed,704)==Poll::Failed);check(allocations==1);check(!gate.waiting());
 ticket=gate.begin(1000);check(advance(ticket,Query::Pending,10999)==Poll::Waiting);check(advance(ticket,Query::Complete,11000)==Poll::Failed);check(allocations==1);
 ticket=gate.begin(12000);check(advance(ticket,Query::Complete,12000)==Poll::Ready);check(allocations==2);
 std::cout<<"{\"result\":\"PASS\",\"checks\":"<<checks<<",\"scope\":\"nonblocking completion state using injected query outcomes; no D3D/GPU execution\"}\n";
}
