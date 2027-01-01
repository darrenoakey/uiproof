import {Queue} from "../explore.mjs";

export const file = "examples/native-coverage-conformance/app.js";
export const subject = ["choose", "chooseNested", "chooseOptional", "chooseSwitch", "chooseTry", "chooseDefault", "chooseLoop", "chooseWhile", "chooseClosure", "chooseAsync", "chooseUnicode", "chooseConcise", "chooseNestedConcise"];
export const boundaries = ["One actual invocation of each function; unselected branches never run."];
export const cases = [{name:"One concrete source branch per construct", reach:["actual branches"]}];
export const mutants = [{name:"wrong-branch", edits:[['    return "α";','    return "wrong";']]}];
export function world(program, setup, count) {
  const queue = new Queue();
  let effects = 0, asyncResult = "";
  program.enter({seen:()=>{effects++},fallback:()=>{effects+=100;return "fallback"},report:(value)=>{asyncResult=value}});
  const got = [
    program.resolve("choose")(true),
    program.resolve("chooseNested")(true,false),
    program.resolve("chooseOptional")(null),
    program.resolve("chooseSwitch")("a"),
    program.resolve("chooseTry")(false),
    program.resolve("chooseDefault")("given"),
    program.resolve("chooseLoop")([1,2]),
    program.resolve("chooseWhile")(false),
    program.resolve("chooseClosure")(true),
    program.resolve("chooseUnicode")(true),
    program.resolve("chooseConcise")(true),
    program.resolve("chooseNestedConcise")(),
  ];
  program.resolve("chooseAsync")(true);
  count("actual branches");
  const mark = () => JSON.stringify({got,effects,asyncResult});
  return {queue,presses:()=>[],before:()=>{},check:()=>mark()===JSON.stringify({got:["α","two","absent","alpha","ok","given",3,"done","live","😀","concise",[3]],effects:1,asyncResult:"resolved"})?"":"wrong actual source branch",mark,refused:()=>program.refused};
}
