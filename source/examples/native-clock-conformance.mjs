import {Queue} from "../explore.mjs";
export const file = "examples/native-clock-conformance/app.js";
export const subject = ["cacheAndSchedule"];
export const boundaries = ["Explicit committed epoch, Sydney local timezone and en-US locale. Date and Intl outer producer boundaries. Real cache age and local scheduling conversion."];
export const cases = [{name:"An exactly minute-old cache and local schedule",reach:["actual clock"]}];
export const mutants = [{name:"wrong-cache-age",edits:[["Date.now() - saved","Date.now() - saved + 1"]]}];
export function world(program,setup,count) {
  const queue=new Queue(),saved=Date.now()-60000;
  program.enter({Date,Intl});
  const answer=program.resolve("cacheAndSchedule")("2026-01-02T03:04",saved);
  count("actual clock");
  const expected=[60000,"2026-01-01T16:04:00.000Z","1/2/2026, 2:04:05 PM","Australia/Sydney"];
  return {queue,presses:()=>[],before:()=>{},check:()=>JSON.stringify(answer)===JSON.stringify(expected)?"":"wrong cache age or local schedule",mark:()=>JSON.stringify(answer),refused:()=>program.refused};
}
