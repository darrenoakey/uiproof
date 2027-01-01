import {Queue} from "../explore.mjs";

export const file = "examples/native-iife-directive/app.html";
const original = `    (() => {
      "use strict";
      function childA() { return "a"; }
      function childB() { return childA(); }
      function report() { record(childB()); }
      function untouched() { return "never"; }
      window.addEventListener("error", report);
    })();`;
export const subject = [original];
export const boundaries = ["A closed event registration and one subsequent actual callback invocation; no browser or network."];
export const cases = [{name:"Inline strict IIFE registers and reports on its subsequent event",reach:["registered","actual callback"]}];
export const mutants = [
  {name:"wrong-callback-value",edits:[['return "a";', 'return "wrong";']]},
  {name:"missing-registration",edits:[['window.addEventListener("error", report);','void report;']]},
];
export function world(program, setup, count) {
  const queue=new Queue(), results=[];
  let registered, fired=false;
  program.enter({window:{addEventListener:(kind, callback)=>{
    if (kind!=="error" || registered!==undefined) throw program.refuse("unexpected listener registration");
    registered=callback;
  }},record:value=>results.push(value)});
  const opening=original.split("\n")[0], closing=original.split("\n").at(-1);
  const start=program.lines.flatMap((line,i)=>line===opening?[i]:[]), end=program.lines.flatMap((line,i)=>line===closing?[i]:[]);
  if(start.length!==1||end.length!==1||end[0]<start[0]) throw program.refuse("excerpt anchors not unique");
  // Re-read the actual source excerpt, including a deliberate mutation.
  void program.excerpt(program.lines.slice(start[0],end[0]+1).join("\n"));
  if(typeof registered==="function"){
    count("registered");
    queue.callback("dispatch error",()=>{fired=true;registered();count("actual callback");});
  }
  return {queue,presses:()=>[],before:()=>{},mark:()=>JSON.stringify([fired,results]),
    check:()=>typeof registered!=="function"?"listener missing":JSON.stringify(results)!==JSON.stringify(fired?["a"]:[])?"wrong registered callback result":"",refused:()=>program.refused};
}
