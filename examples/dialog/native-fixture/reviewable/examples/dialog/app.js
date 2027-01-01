function mountDetails(root) {
  const items = [{id: "alpha", name: "Blue kite", size: "Small"}, {id: "beta", name: "Green bench", size: "Large"}];
  const panel = document.createElement("section");
  panel.id = "details";
  panel.setAttribute("role", "dialog");
  panel.setAttribute("aria-labelledby", "detail-name");
  panel.hidden = true;
  const name = document.createElement("h2");
  name.id = "detail-name";
  const size = document.createElement("p");
  size.id = "detail-size";
  const close = document.createElement("button");
  close.id = "close-details";
  close.type = "button";
  close.textContent = "Close";
  close.onclick = () => { panel.hidden = true; };
  panel.append(name, size, close);
  for (const item of items) {
    const button = document.createElement("button");
    button.id = "open-" + item.id;
    button.type = "button";
    button.textContent = "Details: " + item.name;
    button.onclick = () => {
      name.textContent = item.name;
      size.textContent = item.size;
      panel.hidden = false;
    };
    root.append(button);
  }
  root.append(panel);
}
