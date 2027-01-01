(() => {
  class Card {
    constructor() {
      this.prefix = "card";
    }
    choose(flag) {
      if (flag) {
        return this.prefix + "-on";
      }
      return this.prefix + "-off";
    }
    never() {
      return "not opened";
    }
    optional(value) {
      return value?.title ?? "unset";
    }
  }
  globalThis.Part = {Card};
})();
