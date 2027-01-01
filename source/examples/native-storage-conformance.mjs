// The public producer's original storage cases, bound into actual source
// and run through the ordinary proof engine, rather than a separate test model.
import {cases as storageCases, expected} from "../storage.contract.mjs";
import {Queue} from "../explore.mjs";
import * as storage from "../storage.mjs";
export const file = "examples/native-storage-conformance/app.js";
export const subject = ["play"];
export const boundaries = ["Original producer IndexedDB and localStorage contract, all admitted transaction/reload orders. Each phase is the actual producer source."];
export const cases = Object.keys(storageCases).map((name,index)=>({name,index,reach:["complete"]}));
export const mutants = [{name:"phase-answer-lost",edits:[["tell(await phase(own, tools))","tell(null)"]]}];
export function world(p, setup, count) {
  const phases=storageCases[setup.name], kept=storage.disk(),queue=new Queue(),said=[];
  let ready=false,leave=null;
  const start=()=>{
    const own=storage.page(kept,queue,{refuse:(why)=>p.refuse(why)}),at=said.length;
    ready=false;leave=own.leave;
    const later=()=>new p.language.Promise((resolve)=>{queue.callback("later",resolve);});
    p.enter({});
    void p.resolve("play")(p.resolve("phases"+setup.index)[at],own,p.resolve("help")(own.indexedDB,later),(value)=>{said.push(structuredClone(value));ready=true;},(error)=>{p.refuse(`the case failed: ${error?.stack??error}`);});
  };
  start();
  return {
    queue,refused:()=>p.refused,mark:()=>JSON.stringify(said),before(){},
    presses:()=>ready&&said.length<phases.length?leave().map(([how,run])=>({label:`reload${how}`,run:()=>{run();start();}})):[],
    narrow:(all)=>!ready?all:said.length<phases.length?all.filter(({label})=>label.startsWith("reload")):[],
    check:()=>{if(ready&&said.length===phases.length){count("complete");return JSON.stringify(said)===JSON.stringify(expected[setup.name])?"":"wrong storage phase answer";}return "";},
  };
}
