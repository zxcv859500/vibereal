// Run against a fresh local Studio instance to verify the real parent/child job pipe.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');

const instanceFile = process.env.VIBEREAL_INSTANCE;
if (!instanceFile) throw new Error('Set VIBEREAL_INSTANCE to a running Studio instance.json.');

async function run() {
  const {url} = JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const launch = await fetch(url,{redirect:'manual'});
  const cookie = launch.headers.get('set-cookie')?.split(';',1)[0];
  assert.equal(launch.status,303,'the launch token should establish a local Studio session');
  assert(cookie,'the local Studio session cookie should be present');
  const base = new URL(url).origin;
  const id = `obj_progress_${Date.now()}`;
  const text = '# progress\n'.repeat(150000) + 'v 0 0 0\nv 1 0 0\nv 0 1 0\n' + 'f 1 2 3\n'.repeat(8192);
  assert(Buffer.byteLength(text)<2*1024*1024,'the fixture stays within the normal OBJ input limit');

  let jobDone=false;
  const stages=new Set();
  let statusSamples=0;
  const job=fetch(new URL('/api/runtime/job',base),{
    method:'POST',
    headers:{'Content-Type':'application/json','X-Vibe-Job-ID':id,Cookie:cookie},
    body:JSON.stringify({kind:'obj',name:'progress.obj',text}),
  }).then(async response=>({status:response.status,body:await response.json()})).finally(()=>{jobDone=true;});

  const deadline=Date.now()+20000;
  while(!jobDone&&Date.now()<deadline){
    const response=await fetch(new URL(`/api/runtime/job/status?id=${encodeURIComponent(id)}`,base),{headers:{Cookie:cookie}});
    if(response.ok){
      const status=await response.json();
      if(status.progress){stages.add(status.progress.stage);statusSamples++;}
    }else if(response.status!==404){
      throw new Error(`job status returned HTTP ${response.status}`);
    }
    await new Promise(resolve=>setTimeout(resolve,10));
  }
  assert(jobDone,'the worker should finish within the job deadline');
  const result=await job;
  assert.equal(result.status,200,JSON.stringify(result.body).slice(0,500));
  assert.equal(result.body.indices.length,8192*3);
  assert.deepEqual([...stages].sort(),['mesh','normalize','parse']);
  console.log(`PASS real Studio HTTP job and child stderr IPC exposed ${[...stages].join(', ')} across ${statusSamples} status samples`);

  const cancelID = `obj_cancel_${Date.now()}`;
  const controller = new AbortController();
  let cancelDone = false;
  const canceledJob = fetch(new URL('/api/runtime/job',base),{
    method:'POST',
    headers:{'Content-Type':'application/json','X-Vibe-Job-ID':cancelID,Cookie:cookie},
    body:JSON.stringify({kind:'obj',name:'cancel.obj',text}),
    signal:controller.signal,
  }).finally(()=>{cancelDone=true;});
  let sawProgress=false;
  const cancelDeadline=Date.now()+20000;
  while(!cancelDone&&Date.now()<cancelDeadline){
    const response=await fetch(new URL(`/api/runtime/job/status?id=${encodeURIComponent(cancelID)}`,base),{headers:{Cookie:cookie}});
    if(response.ok){
      const status=await response.json();
      if(status.phase==='running'&&status.progress){sawProgress=true;controller.abort();break;}
    }else if(response.status!==404){throw new Error(`cancel status returned HTTP ${response.status}`);}
    await new Promise(resolve=>setTimeout(resolve,2));
  }
  assert(sawProgress,'the real child should publish progress before cancellation');
  try { await canceledJob; assert.fail('the aborted HTTP request unexpectedly completed'); }
  catch(error){ assert.equal(error.name,'AbortError'); }
  const cleanupDeadline=Date.now()+5000;
  while(Date.now()<cleanupDeadline){
    const response=await fetch(new URL(`/api/runtime/job/status?id=${encodeURIComponent(cancelID)}`,base),{headers:{Cookie:cookie}});
    if(response.status===404)break;
    await new Promise(resolve=>setTimeout(resolve,5));
  }
  const cleaned=await fetch(new URL(`/api/runtime/job/status?id=${encodeURIComponent(cancelID)}`,base),{headers:{Cookie:cookie}});
  assert.equal(cleaned.status,404,'canceled child status should be removed after reaping');

  const retryID=`obj_retry_${Date.now()}`;
  const retry=await fetch(new URL('/api/runtime/job',base),{
    method:'POST',
    headers:{'Content-Type':'application/json','X-Vibe-Job-ID':retryID,Cookie:cookie},
    body:JSON.stringify({kind:'obj',name:'retry.obj',text:'v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3'}),
  });
  assert.equal(retry.status,200,'a new OBJ job should run after cancellation and slot cleanup');
  assert.equal((await retry.json()).indices.length,3);
  console.log('PASS canceled real HTTP OBJ request reaped its child, removed tracked state, and released the worker slot for a successful retry');
}

run().catch(error=>{console.error(error);process.exitCode=1;});
