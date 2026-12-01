import { createHash } from "node:crypto";
import chrome from "../browser/deck.css.txt?raw";
import navigation from "../browser/deck.js.txt?raw";
import { parse, parseFragment, serialize, type DefaultTreeAdapterMap } from "parse5";
import { deckImages, renderDeck, type DeckPage } from "./deck";
import { checkCSS, checkMarkup } from "./offline";

const scriptHash = (script: string) => createHash("sha256").update(script).digest("base64");
const navigationHash = scriptHash(navigation);
const policy = `default-src 'none'; script-src 'sha256-${navigationHash}'; style-src 'unsafe-inline'; img-src data:; font-src 'none'; base-uri 'none'; form-action 'none'`;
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
  const script = match(body.childNodes.at(-1), "script", {});
  if (scriptHash(text(script)) !== navigationHash) throw new Error("invalid deck navigation script");
  const actual = body.childNodes.slice(0, -1);
  const expected = parseFragment(fragment);
  const content = serialize({ ...expected, childNodes: actual });
  if (content !== serialize(parseFragment(fragment))) throw new Error("invalid deck document body or script policy");
  checkCSS(css, "deck document stylesheet", false, images);
  checkMarkup(serialize(match(actual[1], "main", {})), images);
}

export function renderDeckDocument(pages: DeckPage[], title: string) {
  const fragments = renderDeck(pages);
  const authorCSS = fragments.map(page => page.css).filter(Boolean).join("\n");
  const screenCSS = fragments.map(page => page.screenCSS).filter(Boolean).join("\n");
  const css = `${chrome}\n@layer mf-content {${authorCSS}}\n@layer mf-inline {@media screen {${screenCSS}}}`;
  const links = pages.map(page => `<li><a href="#${page.id}">${escapeText(page.title ?? page.id)}</a></li>`).join("");
  const nav = `<nav aria-label="Slide contents"><ol>${links}</ol><div data-controls hidden>` +
    `<button type="button" data-previous>Previous</button><span data-position aria-live="polite"></span>` +
    `<button type="button" data-next>Next</button></div><p data-missing tabindex="-1" hidden>Page not found.</p></nav>`;
  const body = `${nav}<main>${fragments.map(page => page.html).join("")}</main>`;
  const safeTitle = escapeText(title);
  const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="${viewport}">` +
    `<meta http-equiv="Content-Security-Policy" content="${policy}"><title>${safeTitle}</title><style>${css}</style></head>` +
    `<body>${body}<script>${navigation}</script></body></html>`;
  validateDeckDocument(html, title, css, body, deckImages(pages));
  return html;
}

function escapeText(content: string) {
  return content.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll("\r", "&#13;");
}
