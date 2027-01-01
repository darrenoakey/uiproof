import {Queue} from "../explore.mjs";

export const file = "examples/native-script-union-conformance/app.js";
export const subject = ["choose","withFinally","normalJoin","lastLexicalSwitch","lastPlainSwitch","lastLabeledLoop","lastIfSemicolon","lastLexicalFor","lastLexicalForOf","lastLexicalForIn","inNullLiteral","inUndefinedLiteral","inDynamicNull","inDynamicEmpty","inDynamicPattern","denseSwitch","sparseSwitch","fiveSwitch","throwingClose","normalClose"];
export const boundaries = ["Independent concrete cases execute complementary paths and actual empty/ordinary finally entries."];
export const cases = [
  {name:"First independent script",flag:"first",expected:"alpha",reach:["actual independent script"]},
  {name:"Second independent script",flag:"second",expected:"beta",reach:["actual independent script"]},
];
export const mutants = [{name:"base",edits:[['return "alpha";','return "wrong";']]}];
export function world(program,setup,count) {
  let effects=0;
  program.enter({Symbol,seen:()=>{effects++}});
  const actual = [
    program.resolve("choose")(setup.flag),
    program.resolve("withFinally")(setup.flag==="second"),
    program.resolve("normalJoin")(setup.flag==="second"),
    effects,
    program.resolve("lastLexicalSwitch")(true),
    program.resolve("lastPlainSwitch")(true),
    program.resolve("lastLabeledLoop")(true),
    program.resolve("lastIfSemicolon")(true),
    program.resolve("lastLexicalFor")(),
    program.resolve("lastLexicalForOf")(),
    program.resolve("lastLexicalForIn")(),
    program.resolve("inNullLiteral")(),
    program.resolve("inUndefinedLiteral")(),
    program.resolve("inDynamicNull")(null),
    program.resolve("inDynamicEmpty")({}),
    program.resolve("inDynamicPattern")(null),
    program.resolve("denseSwitch")(1),
    program.resolve("sparseSwitch")(1),
    program.resolve("fiveSwitch")(1),
    program.resolve("throwingClose")(),
    program.resolve("normalClose")(),
  ];
  const status = setup.flag==="second"?"caught":"normal";
  count("actual independent script");
  return {queue:new Queue(),presses:()=>[],before:()=>{},mark:()=>JSON.stringify(actual),check:()=>JSON.stringify(actual)===JSON.stringify([setup.expected,status,status,1,1,1,1,1,1,1,"a",1,1,1,1,1,"one","one","one","caught","normal close"])?"":"wrong actual independent script",refused:()=>program.refused};
}
