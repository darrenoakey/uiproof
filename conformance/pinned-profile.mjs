// A producer-only observation of the exact pinned browser profiles.
// This is NOT the strict all-engine qualification in run.mjs. That original
// verdict must still fail on Firefox's two known strict divergences. This
// verifier never changes a source proof, its browser results or its receipt.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {pathToFileURL} from "node:url";
import {parseArgs} from "node:util";
import {cases, expected, modelRefusals} from "../source/contract.mjs";

const optionName = "an option reflects its own disabled attribute without changing its selected choice";
const enterName = "one real Enter disables its native button with focus retained through keyup";
const engineNames = ["chromium","firefox","webkit"];
const versions = {chromium:"159.0.8154.6",firefox:"159.0",webkit:"27.2"};
const expectedFaults = {"noop-renderer":"open A1","loaded-not-rendered":"deliver A2","resource-key-only":"deliver A1 late"};
const expectedSteps = ["open A1","close","reopen as A2","deliver A1 late","deliver A2","repeat A1","repeat A2"];
const activation = [["keydown",true,false],["keypress",true,false],["click",true,false]];
const focusLost = [["blur",false,true],["focusout",false,true]];
const firefoxOption = structuredClone(expected[optionName]);
assert.deepEqual(firefoxOption[10], [false,"y",true]);
firefoxOption[10] = [false,"",false];
const firefoxEnter = [false,true,[...activation,...focusLost]];

const hex = (s, length) => typeof s === "string" && s.length === length && /^[0-9a-f]+$/.test(s);
const eq = (a,b,message) => assert.deepEqual(a,b,message);

function fixedHost(result,name) {
  assert.equal(result.fixed?.conforms,true,name+" fixed host did not conform");
  eq(result.fixed.steps?.map((one) => one.step),expectedSteps,name+" fixed steps differ");
  for (const one of result.fixed.steps) {
    assert.ok(one.dom && Number.isSafeInteger(one.mutations) && one.mutations >= 0,name+" fixed step evidence absent");
  }
  eq(Object.keys(result.fixed.pictures),["collapsed","busy","loaded"],name+" picture evidence differs");
  const pictures = Object.values(result.fixed.pictures);
  assert.ok(pictures.every((s) => hex(s,64)) && new Set(pictures).size === 3,name+" distinct pictures absent");
  eq(Object.keys(result.faults),Object.keys(expectedFaults),name+" fault enrollment differs");
  for (const [fault,step] of Object.entries(expectedFaults)) {
    const actual = result.faults[fault];
    assert.equal(actual.refused,true,name+" missed "+fault);
    assert.equal(actual.expected,step,name+" changed fault target");
    assert.equal(actual.failed,step,name+" wrong fault location");
    assert.ok(typeof actual.because === "string" && actual.because.length > 0,name+" missing fault reason");
  }
}

function strictEnter(actual,name) {
  assert.ok(Array.isArray(actual) && actual.length === 3 && typeof actual[0] === "boolean",name+" invalid Enter observation");
  assert.equal(actual[1],true,name+" control not disabled");
  const prefix = [...activation,["keyup",true,true]];
  eq(actual[2].slice(0,prefix.length),prefix,name+" changed strict key trace");
  eq(actual[2].slice(prefix.length),actual[0] ? [] : focusLost,name+" changed strict later focus trace");
}

export function verifyPinnedBrowserProfiles(report,{digest,commit,strictExit}) {
  assert.ok(hex(digest,64) && hex(commit,40),"exact fresh bundle/source identity required");
  assert.equal(strictExit,1,"strict original run must independently reject the known Firefox divergences");
  assert.equal(report.schema,"uiproof.conformance/2");
  assert.equal(report.status,"complete");
  assert.equal(report.bundle_sha256,digest);
  assert.equal(report.commit,commit);
  assert.ok(hex(report.host_sha256,64),"actual fixed host digest absent");
  eq(Object.keys(report.engines),engineNames);
  eq(Object.keys(cases),Object.keys(expected));
  eq(Object.keys(modelRefusals),[optionName]);
  assert.equal(Object.keys(cases).length,78,"profile belongs to the exact portable primitive enrollment");

  for (const name of engineNames) {
    const result=report.engines[name], primitives=result.primitives;
    assert.equal(result.version,versions[name],name+" exact engine version differs");
    assert.equal(primitives.checked,78,name+" primitive enrollment differs");
    eq(Object.keys(primitives.observations),["strictOptionSelectedness","enterActivation"],name+" missing or extra profile observations");
    assert.equal(primitives.observations.enterActivation.commonActivation,true,name+" portable activation not observed");
    fixedHost(result,name);
    if (name !== "firefox") {
      assert.equal(result.status,"conforms",name+" strict verdict differs");
      eq(primitives.broken,[],name+" unexpected primitive divergence");
      eq(primitives.observations.strictOptionSelectedness,expected[optionName],name+" strict selectedness differs");
      strictEnter(primitives.observations.enterActivation.actual,name);
    } else {
      assert.equal(result.status,"does not conform","Firefox strict failure must remain explicit");
      eq(primitives.broken,[
        {name:optionName,got:JSON.stringify(firefoxOption)},
        {name:enterName,got:JSON.stringify(firefoxEnter)},
      ],"Firefox diverged in some other assertion, or the profile changed");
      eq(primitives.observations.strictOptionSelectedness,firefoxOption,"Firefox selectedness observation differs");
      eq(primitives.observations.enterActivation.actual,firefoxEnter,"Firefox Enter observation differs");
    }
  }
  return {
    schema:"uiproof.pinned-browser-profile-observation/1",
    status:"exact-portable-subset-and-known-strict-divergences-observed",
    strict_original_status:"does not conform",
    bundle_sha256:digest,commit,
    engines:Object.fromEntries(engineNames.map((name) => [name,{
      version:report.engines[name].version,
      strict_status:report.engines[name].status,
      strict_divergences:report.engines[name].primitives.broken.map((one) => one.name),
      fixed_host_conforms:true,three_named_faults_refused:true,
      portable_activation_observed:true,
    }])),
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const {values} = parseArgs({options:{report:{type:"string"},digest:{type:"string"},commit:{type:"string"},"strict-exit":{type:"string"}}});
    if (!values.report || !values.digest || !values.commit || values["strict-exit"] !== "1") throw Error("usage: node pinned-profile.mjs --report FRESH_REPORT --digest SHA256 --commit SHA --strict-exit 1");
    const report = JSON.parse(readFileSync(values.report,"utf8"));
    console.log(JSON.stringify(verifyPinnedBrowserProfiles(report,{digest:values.digest,commit:values.commit,strictExit:1})));
  } catch (error) {
    console.error("pinned browser profile not observed: "+String(error.message));
    process.exitCode=2;
  }
}
