function choose(flag) {
  if (flag === "first") {
    return "alpha";
  }
  if (flag === "second") {
    return "beta";
  }
  return "never";
}

function withFinally(flag) {
  try {
    if (flag) throw new Error("wanted");
    return "normal";
  } catch (err) {
    return "caught";
  } finally {}
}
function normalJoin(flag) {
  let result;
  try {
    if (flag) throw new Error("wanted");
    result = "normal";
  } catch (err) {
    result = "caught";
  } finally {
    seen();
  }
  return result;
}

function lastLexicalSwitch(flag) {
  switch (flag) {
    case true:
      let answer = 1;
      return answer;
    default:
      seen();
  }
  // lexical-switch trailing comment
}
function lastPlainSwitch(flag) {
  switch (flag) {
    case true:
      return 1;
    default:
      seen();
  }
  // plain-switch trailing comment
}
function lastLabeledLoop(flag) {
  loop: while (flag) {
    return 1;
  }
  // labeled-loop trailing comment
}
function lastIfSemicolon(flag) {
  if (flag) return 1;
  ;
  // trailing empty statement comment
}
function lastLexicalFor() {
  for (let i = 1; i < 2; i++) {
    return i;
  }
  // lexical-for trailing comment
}
function lastLexicalForOf() {
  for (const v of [1]) {
    return v;
  }
  // lexical-for-of trailing comment
}
function lastLexicalForIn() {
  for (let key in {a:1}) {
    return key;
  }
  // lexical-for-in trailing comment
}

function inNullLiteral() {
  for (var key in null) {
    if (key) seen();
  }
  return 1;
}
function inUndefinedLiteral() {
  for (var key in undefined) {
    if (key) seen();
  }
  return 1;
}
function inDynamicNull(value) {
  for (var key in value) {
    if (key) seen();
  }
  return 1;
}
function inDynamicEmpty(value) {
  for (var key in value) {
    if (key) seen();
  }
  return 1;
}
function inDynamicPattern(value) {
  for (var {length} in value) {
    if (length) seen();
  }
  return 1;
}

function denseSwitch(value) {
  let result = "";
  switch (value) {
    case 0: result += "zero";
    case -0: result += "duplicate"; break;
    case 1: result += "one"; break;
    case 2: result += "two"; break;
    case 3: result += "three"; break;
    case 4: result += "four"; break;
    case 5: result += "five"; break;
    case value + 1: result += "dynamic"; break;
    case 0: result += "later duplicate"; break;
  }
  return result;
}
function sparseSwitch(value) {
  let result = "";
  switch (value) {
    case 0: result += "zero";
    case -0: result += "duplicate"; break;
    case 1: result += "one"; break;
    case 200: result += "two"; break;
    case 300: result += "three"; break;
    case 400: result += "four"; break;
    case 500: result += "five"; break;
  }
  return result;
}
function fiveSwitch(value) {
  let result = "";
  switch (value) {
    case 0: result += "zero";
    case -0: result += "duplicate"; break;
    case 1: result += "one"; break;
    case 2: result += "two"; break;
    case 3: result += "three"; break;
    case 4: result += "four"; break;
  }
  return result;
}

function throwingClose() {
  const iterable = {
    [Symbol.iterator]() {
      return {
        next() { return {done:false,value:1}; },
        return() { throw new Error("close"); }
      };
    }
  };
  try {
    for (const value of iterable) {
      break;
    }
    seen();
    return "not reached";
  } catch (err) {
    return "caught";
  }
}
function normalClose() {
  const iterable = {
    [Symbol.iterator]() {
      return {
        next() { return {done:false,value:1}; },
        return() { return {done:true}; }
      };
    }
  };
  for (const value of iterable) {
    break;
  }
  return "normal close";
}
