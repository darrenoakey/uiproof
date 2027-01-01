import {Queue} from "../explore.mjs";
export const file="examples/native-module-coverage-conformance/app.js";
export const modules={Part:"examples/native-module-coverage-conformance/part.js"};
export const subject=["display","Part.choose","Part.never","Part.optional"];
export const boundaries=["Actual shipped class module and named class methods; only choose(true) is invoked."];
export const cases=[{name:"The shipped class chooses visible content",reach:["actual class branch"]}];
export const mutants=[{name:"wrong-class-content",in:"Part",edits:[['return this.prefix + "-on";','return this.prefix + "-wrong";']]}];
export function world(p,setup,count){
  const queue=new Queue();
  p.enter({});
  const answer=p.resolve("display")(true);
  count("actual class branch");
  return {queue,presses:()=>[],before:()=>{},check:()=>answer==="card-on"?"":"wrong class content",mark:()=>answer,refused:()=>p.refused};
}
