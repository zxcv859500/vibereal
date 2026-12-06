const fs=require('node:fs');
const {projectScreen}=require('../web/game-ui/layout.js');
const clone=x=>JSON.parse(JSON.stringify(x));
const rect=(position,size,anchor=[0,0],pivot=[0,0])=>({anchor,pivot,position,size});
function node(id,type,parent,r){const n={id,name:id,type,parent,rect:r,visible:true,enabled:true,hitTest:'none'};if(type==='container')Object.assign(n,{layout:'canvas',gap:7,padding:[10,20,15,25],clip:true,background:'#00000000'});else Object.assign(n,{text:'한글\u0000끝',fontSize:24,color:'#FFFFFFFF',align:'left',wrap:true});return n;}
function fixture(name,flow='',viewport=[600,300],zero=false){
 const root=node('root','container','',rect([0,0],[400,300]));root.padding=[0,0,0,0];
 const parent=node('parent','container','root',rect([30,25],[300,240]));if(flow)parent.layout=flow;
 const target=node('target',flow?'container':'text','parent',flow?rect([0,0],[80,40]):rect([5,-7],zero?[0,0]:[80,40],[.5,.5],[.25,.75]));target.enabled=false;
 const nodes=[root,parent,target];
 if(flow){const inner=node('inner','text','target',rect([1,1],[4,4]));inner.visible=false;const hidden=node('hidden','text','parent',rect([0,0],[50,50]));hidden.visible=false;nodes.push(inner,hidden,node('second','text','parent',rect([0,0],[60,30])),node('third','text','parent',rect([0,0],[40,20])));}
 const screen={id:name,name,role:'hud',modal:false,levels:[],root:'root',nodes};const ui={version:1,referenceSize:[400,300],images:[],screens:[screen]};
 return {name,ui,screen,width:viewport[0],height:viewport[1],projection:projectScreen(ui,name,...viewport,{},{}),view:{width:1000,height:600,handleScale:1}};
}
const fixtures=[fixture('canvas'),fixture('scaled','',[200,150]),fixture('row','row'),fixture('column','column'),fixture('zero','',[600,300],true)];
const picking=fixture('picking');
const covered=clone(picking.screen.nodes[2]);covered.id=covered.name='covered';covered.color='#FFFFFF00';
const hidden=clone(covered);hidden.id=hidden.name='hidden';hidden.visible=false;
const clipped=node('clipped','text','parent',rect([250,0],[80,40]));
const hiddenParent=node('hiddenParent','container','root',rect([0,0],[600,300]));hiddenParent.visible=false;hiddenParent.padding=[0,0,0,0];
const hiddenChild=node('hiddenChild','text','hiddenParent',rect([162.5,105.5],[80,40]));
picking.screen.nodes.push(covered,hidden,clipped,hiddenParent,hiddenChild);
picking.projection=projectScreen(picking.ui,'picking',600,300,{},{});fixtures.push(picking);
const clippedFlow=fixture('clippedflow','column');clippedFlow.screen.nodes[1].rect.size[1]=70;
clippedFlow.projection=projectScreen(clippedFlow.ui,'clippedflow',600,300,{},{});fixtures.push(clippedFlow);

if(process.argv[2]==='verify'){
 const results=JSON.parse(fs.readFileSync(process.argv[3],'utf8'));let count=0;
 for(const result of results){const f=fixtures.find(x=>x.name===result.fixture);const ui=clone(f.ui);ui.screens=[result.screen];const p=projectScreen(ui,f.name,f.width,f.height,{},{});const n=p.nodes.find(x=>x.id==='target');
  for(let i=0;i<4;i++)if(Math.abs(n.rect[i]-result.expected[i])>1e-8)throw Error(result.name+' actual JS rectangle mismatch '+JSON.stringify(n.rect));
  count++;}
 console.log('PASS '+count+' edited candidates through actual JS validation/layout');
}else process.stdout.write(JSON.stringify(fixtures));
