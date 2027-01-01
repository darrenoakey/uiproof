/* Actual canonical fixture byte operations used by producer source proofs. */
(async()=>{
 const a=Buffer.from("AQIDBA==","base64"),b=Buffer.from(a),c=Buffer.from("hello");
 const combined=Buffer.concat([a,b,c]);
 const digest=await crypto.subtle.digest("SHA-256",combined);
 return {a:Array.from(a),copy:Array.from(b),text:Array.from(c),combined:Array.from(combined),
  base64:combined.toString("base64"),hex:combined.toString("hex"),length:combined.length,
  sha256:Array.from(new Uint8Array(digest))};
})()
