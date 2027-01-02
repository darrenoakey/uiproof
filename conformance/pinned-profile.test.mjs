// These are synthetic verifier controls, never a browser receipt. The actual
// producer browser job supplies a fresh original run report with real evidence.
import assert from "node:assert/strict";
import {test} from "node:test";
import {expected} from "../source/contract.mjs";
import {verifyPinnedBrowserProfiles} from "./pinned-profile.mjs";

const optionName="an option reflects its own disabled attribute without changing its selected choice";
const enterName="one real Enter disables its native button with focus retained through keyup";
const identity={digest:"a".repeat(64),commit:"b".repeat(40),strictExit:1};
const activation=[["keydown",true,false],["keypress",true,false],["click",true,false]];
const focusLost=[["blur",false,true],["focusout",false,true]];
const fixedHost=()=>({
  conforms:true,
  steps:["open A1","close","reopen as A2","deliver A1 late","deliver A2","repeat A1","repeat A2"].map((step)=>({step,dom:{synthetic:true},mutations:0})),
  pictures:{collapsed:"1".repeat(64),busy:"2".repeat(64),loaded:"3".repeat(64)},
});
const faults=()=>Object.fromEntries(Object.entries({"noop-renderer":"open A1","loaded-not-rendered":"deliver A2","resource-key-only":"deliver A1 late"}).map(([name,step])=>[name,{refused:true,expected:step,failed:step,because:"synthetic control only"}]));
function synthetic() {
  const strictEnter=[true,true,[...activation,["keyup",true,true]]];
  const firefoxEnter=[false,true,[...activation,...focusLost]];
  const firefoxOption=structuredClone(expected[optionName]); firefoxOption[10]=[false,"",false];
  const engine=(version,actual,selectedness,broken=[])=>({
    version,status:broken.length?"does not conform":"conforms",fixed:fixedHost(),faults:faults(),
    primitives:{checked:78,broken,observations:{strictOptionSelectedness:structuredClone(selectedness),enterActivation:{commonActivation:true,actual:structuredClone(actual)}}},
  });
  return {schema:"uiproof.conformance/2",status:"complete",bundle_sha256:identity.digest,commit:identity.commit,host_sha256:"c".repeat(64),
    engines:{
      chromium:engine("159.0.8154.6",strictEnter,expected[optionName]),
      firefox:engine("159.0",firefoxEnter,firefoxOption,[{name:optionName,got:JSON.stringify(firefoxOption)},{name:enterName,got:JSON.stringify(firefoxEnter)}]),
      webkit:engine("27.2",strictEnter,expected[optionName]),
    }};
}

test("synthetic exact profile control retains strict Firefox failure instead of passing it",()=>{
  const r=synthetic(), before=structuredClone(r);
  const outcome=verifyPinnedBrowserProfiles(r,identity);
  assert.equal(outcome.status,"exact-portable-subset-and-known-strict-divergences-observed");
  assert.equal(outcome.strict_original_status,"does not conform");
  assert.equal(outcome.engines.firefox.strict_status,"does not conform");
  assert.deepEqual(r,before);
});

test("synthetic profile controls refuse missing, changed or extra evidence",()=>{
  const wrong=[
    ["incomplete",(r)=>{r.status="incomplete";}],
    ["wrong digest",(r)=>{r.bundle_sha256="d".repeat(64);}],
    ["wrong source",(r)=>{r.commit="d".repeat(40);}],
    ["missing engine",(r)=>{delete r.engines.firefox;}],
    ["new Firefox version",(r)=>{r.engines.firefox.version="160.0";}],
    ["unobserved engine",(r)=>{r.engines.firefox.status="not observed";}],
    ["strict falsely conforms",(r)=>{r.engines.firefox.status="conforms";}],
    ["missing strict failure",(r)=>{r.engines.firefox.primitives.broken.pop();}],
    ["extra strict failure",(r)=>{r.engines.firefox.primitives.broken.push({name:"other",got:"false"});}],
    ["different strict option value",(r)=>{r.engines.firefox.primitives.observations.strictOptionSelectedness[10]=[false,"y",true];}],
    ["different strict Enter trace",(r)=>{r.engines.firefox.primitives.observations.enterActivation.actual[2].pop();}],
    ["portable activation not observed",(r)=>{r.engines.firefox.primitives.observations.enterActivation.commonActivation=false;}],
    ["fewer primitive cases",(r)=>{r.engines.firefox.primitives.checked=77;}],
    ["missing profile trace",(r)=>{delete r.engines.firefox.primitives.observations;}],
    ["other browser primitive failure",(r)=>{r.engines.webkit.primitives.broken.push({name:"other",got:"false"});}],
    ["fixed host failed",(r)=>{r.engines.firefox.fixed.conforms=false;}],
    ["missing fixed step",(r)=>{r.engines.firefox.fixed.steps.pop();}],
    ["same picture",(r)=>{r.engines.firefox.fixed.pictures.busy=r.engines.firefox.fixed.pictures.collapsed;}],
    ["omitted fault",(r)=>{delete r.engines.firefox.faults["resource-key-only"];}],
    ["missed fault",(r)=>{r.engines.firefox.faults["resource-key-only"].refused=false;}],
    ["wrong fault timing",(r)=>{r.engines.firefox.faults["resource-key-only"].failed="deliver A2";}],
    ["missing fault reason",(r)=>{r.engines.firefox.faults["resource-key-only"].because="";}],
  ];
  for(const [name,change] of wrong) {
    const r=synthetic(); change(r);
    assert.throws(()=>verifyPinnedBrowserProfiles(r,identity),undefined,name);
  }
  assert.throws(()=>verifyPinnedBrowserProfiles(synthetic(),{...identity,strictExit:0}));
  assert.throws(()=>verifyPinnedBrowserProfiles(synthetic(),{...identity,strictExit:2}));
});
