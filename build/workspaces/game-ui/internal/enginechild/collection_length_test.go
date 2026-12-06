package enginechild

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestTypedCollectionExpressionsRunInEngineChildVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/value_types.js", "scene/components.js", "scene/format.js", "runtime/behavior.js")
	if err != nil {
		t.Fatal(err)
	}
	_, err = vm.RunString(`(()=>{
      const arrayType={version:1,root:{kind:'array',items:{kind:'string'}}};
      const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
      const numberArrayType={version:1,root:{kind:'array',items:{kind:'number'}}};
      const logic={version:8,signals:[],functions:[],variables:[
        {id:'items',name:'아이템',scope:'level',type:'array',typeSchema:arrayType,initial:['key','map']},
        {id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{one:1,two:2}},
        {id:'itemCount',name:'아이템 수',scope:'level',type:'number',initial:0},
        {id:'scoreCount',name:'점수 항목 수',scope:'level',type:'number',initial:0},
        {id:'itemName',name:'아이템 이름',scope:'level',type:'string',initial:''},
        {id:'score',name:'점수 값',scope:'level',type:'number',initial:0},
        {id:'containsItem',name:'아이템 포함',scope:'level',type:'boolean',initial:false},
        {id:'hasScore',name:'점수 키 있음',scope:'level',type:'boolean',initial:false},
        {id:'missingScore',name:'없는 점수 키',scope:'level',type:'boolean',initial:true},
        {id:'numbers',name:'숫자',scope:'level',type:'array',typeSchema:numberArrayType,initial:[10,-1,2]},
        {id:'sortedNumbers',name:'정렬된 숫자',scope:'level',type:'array',typeSchema:numberArrayType,initial:[]},
        {id:'loopNumbers',name:'순회 숫자',scope:'level',type:'array',typeSchema:numberArrayType,initial:[3,1,2]},
        {id:'currentItem',name:'현재 항목',scope:'level',type:'number',initial:0},
        {id:'currentIndex',name:'현재 인덱스',scope:'level',type:'number',initial:0},
        {id:'loopSum',name:'순회 합계',scope:'level',type:'number',initial:0}
      ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
        {type:'set',variable:'level:items',value:{kind:'operation',op:'append',args:[{kind:'variable',variable:'level:items'},'new']}},
        {type:'set',variable:'level:items',value:{kind:'operation',op:'removeAt',args:[{kind:'variable',variable:'level:items'},0]}},
        {type:'set',variable:'level:scores',value:{kind:'operation',op:'put',args:[{kind:'variable',variable:'level:scores'},'three',3]}},
        {type:'set',variable:'level:scores',value:{kind:'operation',op:'delete',args:[{kind:'variable',variable:'level:scores'},'one']}},
        {type:'set',variable:'level:itemCount',value:{kind:'operation',op:'length',args:[{kind:'variable',variable:'level:items'}]}},
        {type:'set',variable:'level:scoreCount',value:{kind:'operation',op:'length',args:[{kind:'variable',variable:'level:scores'}]}},
        {type:'set',variable:'level:itemName',value:{kind:'operation',op:'get',args:[{kind:'variable',variable:'level:items'},1]}},
        {type:'set',variable:'level:score',value:{kind:'operation',op:'get',args:[{kind:'variable',variable:'level:scores'},'three']}},
        {type:'set',variable:'level:containsItem',value:{kind:'operation',op:'contains',args:[{kind:'variable',variable:'level:items'},'new']}},
        {type:'set',variable:'level:hasScore',value:{kind:'operation',op:'hasKey',args:[{kind:'variable',variable:'level:scores'},'three']}},
        {type:'set',variable:'level:missingScore',value:{kind:'operation',op:'hasKey',args:[{kind:'variable',variable:'level:scores'},'missing']}},
        {type:'set',variable:'level:sortedNumbers',value:{kind:'operation',op:'sort',args:[{kind:'variable',variable:'level:numbers'}]}},
        {type:'forEach',variable:'level:loopNumbers',itemVariable:'level:currentItem',indexVariable:'level:currentIndex',actions:[
          {type:'add',variable:'level:loopSum',value:{kind:'variable',variable:'level:currentItem'}}
        ]}
      ]}]};
      const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
      const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
      const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{});
      behavior.tick(0);
      const values=behavior.snapshot().variables;
      if(values['level:itemCount']!==2||values['level:scoreCount']!==2||values['level:itemName']!=='new'||values['level:score']!==3||values['level:containsItem']!==true||values['level:hasScore']!==true||values['level:missingScore']!==false||JSON.stringify(values['level:sortedNumbers'])!==JSON.stringify([-1,2,10])||JSON.stringify(values['level:numbers'])!==JSON.stringify([10,-1,2])||values['level:loopSum']!==6||values['level:currentItem']!==2||values['level:currentIndex']!==2)throw Error('collection expressions returned incorrect values: '+JSON.stringify(values));
    })()`)
	if err != nil {
		t.Fatal(err)
	}
}
