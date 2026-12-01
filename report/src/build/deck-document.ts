import { parse, parseFragment, serialize, type DefaultTreeAdapterMap } from "parse5";
import { deckImages, renderDeck, type DeckPage } from "./deck";
import { checkCSS, checkMarkup } from "./offline";

const policy = "default-src 'none'; script-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src 'none'; base-uri 'none'; form-action 'none'";
const viewport = "width=device-width, initial-scale=1";

type Element = DefaultTreeAdapterMap["element"];
type Node = DefaultTreeAdapterMap["childNode"];

function match(node: Node | undefined, tag: string, expected: Record<string, string>): Element {
  if (!node || !("tagName" in node) || node.tagName !== tag ||
    node.attrs.length !== Object.keys(expected).length ||
    node.attrs.some(attr => attr.namespace || expected[attr.name] !== attr.value)) {
    throw new Error(`invalid deck document: expected <${tag}> with fixed attributes`);
  }
  return node;
}

function text(node: Element) {
  if (node.childNodes.some(child => !("value" in child))) {
    throw new Error(`invalid deck document: expected text in <${node.tagName}>`);
  }
  return node.childNodes.map(child => "value" in child ? child.value : "").join("");
}

export function validateDeckDocument(document: string, title: string, css: string, fragment: string, images: ReadonlySet<string>) {
  const parsed = parse(document, { onParseError(error) { throw new Error(`invalid deck document: ${error.code}`); } });
  if (parsed.childNodes.length !== 2 || parsed.childNodes[0].nodeName !== "#documentType" || parsed.mode !== "no-quirks") {
    throw new Error("invalid deck document: expected an HTML doctype");
  }
  const html = match(parsed.childNodes[1], "html", { lang: "en" });
  if (html.childNodes.length !== 2) throw new Error("invalid deck document structure");
  const head = match(html.childNodes[0], "head", {});
  const body = match(html.childNodes[1], "body", {});
  if (head.childNodes.length !== 5) throw new Error("invalid deck document head or script policy");
  match(head.childNodes[0], "meta", { charset: "utf-8" });
  match(head.childNodes[1], "meta", { name: "viewport", content: viewport });
  match(head.childNodes[2], "meta", { "http-equiv": "Content-Security-Policy", content: policy });
  if (text(match(head.childNodes[3], "title", {})) !== title ||
    text(match(head.childNodes[4], "style", {})) !== css) {
    throw new Error("invalid deck document title or stylesheet");
  }
  const content = serialize(body);
  if (content !== serialize(parseFragment(fragment))) throw new Error("invalid deck document body or script policy");
  checkCSS(css, "deck document stylesheet", false, images);
  checkMarkup(content, images);
}

export function renderDeckDocument(pages: DeckPage[], title: string) {
  const fragments = renderDeck(pages);
  const css = fragments.map(page => page.css).filter(Boolean).join("\n");
  const body = fragments.map(page => page.html).join("");
  const safeTitle = title.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll("\r", "&#13;");
  const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="${viewport}">` +
    `<meta http-equiv="Content-Security-Policy" content="${policy}"><title>${safeTitle}</title><style>${css}</style></head>` +
    `<body>${body}</body></html>`;
  validateDeckDocument(html, title, css, body, deckImages(pages));
  return html;
}
