function choose(flag) {
  if (flag) {
    return "α";
  }
  return "β";
}

function chooseNested(flag, other) {
  return flag && (other ? "one" : "two");
}

function chooseOptional(value) {
  return value?.nested?.read() ?? "absent";
}

function chooseSwitch(value) {
  switch (value) {
    case "a": return "alpha";
    case "b": return "beta";
    default: return "other";
  }
}

function chooseTry(flag) {
  try {
    if (flag) throw new Error("no");
    return "ok";
  } catch (err) {
    return "caught";
  } finally {
    seen();
  }
}

function chooseDefault(value = fallback()) {
  return value;
}

function chooseLoop(values) {
  let sum = 0;
  for (const value of values) {
    if (value < 0) continue;
    if (value > 10) break;
    sum += value;
  }
  return sum;
}

function chooseWhile(flag) {
  while (flag) {
    flag = false;
    seen();
  }
  return "done";
}

function chooseClosure(flag) {
  const make = (value) => {
    if (value) {
      return "live";
    }
    return "unused";
  };
  const dormant = () => {
    seen();
    return "dormant";
  };
  return make(flag);
}

async function chooseAsync(value) {
  const resolved = await Promise.resolve(value);
  if (resolved) {
    report("resolved");
  } else {
    report("unused async");
  }
}

function chooseUnicode(flag) {
  return flag ? "😀" : "never";
}

const chooseConcise = (flag) => flag ? "concise" : "unused concise";

function chooseNestedConcise() {
  return [1,2].map((v) => v + 1).filter((v) => v > 2);
}
