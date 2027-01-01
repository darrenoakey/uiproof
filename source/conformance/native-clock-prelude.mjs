// Producer-only deterministic qualification. Never imported by a consumer.
// The signed test driver supplies the exact committed clock pin and starts
// Node with TZ=UTC LANG=en_US.UTF-8; receipt comparison independently binds it.
import {mock} from "node:test";
const epoch=process.env.UIPROOF_QUALIFIED_CLOCK_MS;
if(!/^-?(?:0|[1-9][0-9]*)$/.test(epoch??"")||!Number.isSafeInteger(Number(epoch))||Math.abs(Number(epoch))>8640000000000000)throw Error("unqualified explicit clock epoch");
const {timeZone,locale}=new Intl.DateTimeFormat().resolvedOptions();
if(!["UTC","Australia/Sydney"].includes(timeZone)||timeZone!==process.env.UIPROOF_QUALIFIED_CLOCK_ZONE||locale!=="en-US")throw Error("unqualified explicit clock time zone/locale");
mock.timers.enable({apis:["Date"],now:Number(epoch)});
