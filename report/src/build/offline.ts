import { parseFragment, type DefaultTreeAdapterMap } from "parse5";

// The CommonJS exports inline the CSS parser's data when esbuild bundles them.
const { parse: cssParse, walk } = require("css-tree") as typeof import("css-tree");

const embeddedImage = /^data:image\/(?:png|gif|jpeg|webp|avif|bmp|x-icon);base64,[a-z0-9+/]+=*$/i;
const deckBitmap = /^data:image\/(?:png|jpeg|webp);base64,[a-z0-9+/]+=*$/i;
const embeddedFont = /^data:font\/woff2;base64,([a-z0-9+/]+={0,2})$/i;
const localFragment = /^#[^\s]*$/;

function isEmbeddedWOFF2(value: string): boolean {
  const match = embeddedFont.exec(value);
  if (!match || match[1].length % 4 !== 0) return false;
  const bytes = Buffer.from(match[1], "base64");
  return bytes.length >= 48 && bytes.subarray(0, 4).equals(Buffer.from("wOF2")) &&
    bytes.readUInt32BE(8) === bytes.length;
}

export function checkCSS(css: string, context: string, declaration = false, deckImages?: ReadonlySet<string>) {
  const invalid = (value: string): never => { throw new Error(`${context}: external or unsupported CSS resource ${value}`); };
  const tree = cssParse(css, {
    context: declaration ? "declarationList" : "stylesheet",
    onParseError(error) { throw new Error(`${context}: ${error.message}`); },
  });
  walk(tree, function (node, _item, list) {
    if (node.type === "Url" && !localFragment.test(node.value) && !isImage(node.value, deckImages)) {
      const src = this.declaration;
      const fontFace = this.atrule;
      if (deckImages || fontFace?.name.toLowerCase() !== "font-face" || fontFace.block !== this.block ||
        src?.property.toLowerCase() !== "src" || src.value.type !== "Value" ||
        src.value.children !== list || !isEmbeddedWOFF2(node.value)) invalid(node.value);
    }
    if (node.type === "Atrule" && node.name.toLowerCase() === "import") invalid("@import");
    if (node.type === "Function" && /^(?:-webkit-)?image-set$/i.test(node.name)) invalid(node.name);
    if (node.type === "Raw" && /url|image-set|@import|\\/i.test(node.value)) invalid(node.value);
  });
}

const activeTags = new Set(["script", "iframe", "object", "embed", "base", "link", "meta", "video", "audio", "source", "track", "portal", "frame", "fencedframe"]);
const resourceAttrs = new Set(["src", "srcset", "imagesrcset", "imagesizes", "poster", "background", "manifest", "ping", "attributionsrc", "data", "srcdoc", "action", "formaction", "codebase", "archive", "dynsrc", "lowsrc"]);
const svgPaint = new Set(["fill", "stroke", "filter", "mask", "clip-path", "marker-start", "marker-mid", "marker-end", "cursor"]);

export function checkMarkup(fragment: string, deckImages?: ReadonlySet<string>) {
  const image = (value: string) => isImage(value, deckImages);
  function visit(node: DefaultTreeAdapterMap["childNode"] | DefaultTreeAdapterMap["documentFragment"]) {
    if ("tagName" in node) {
      const tag = node.tagName.toLowerCase();
      if (activeTags.has(tag) || (node.namespaceURI.endsWith("/svg") && /^(animate|set)/.test(tag))) {
        const resource = node.attrs.find(attr => attr.name === "href" || attr.name === "src");
        if (resource) {
          throw new Error(`offline markup: unsupported resource <${tag}> ${resource.name}=${JSON.stringify(resource.value)}`);
        }
        throw new Error(`offline markup: unsupported <${tag}> element`);
      }
      if (tag === "style") {
        checkCSS(node.childNodes.map(child => "value" in child ? child.value : "").join(""), "<style>", false, deckImages);
      }
      for (const attr of node.attrs) {
        const { name, value } = attr;
        const where = `<${tag}> ${name}`;
        if (name === "style") checkCSS(value, where, true, deckImages);
        if (svgPaint.has(name) && /url|\\/i.test(value)) checkCSS(`${name}:${value}`, where, true, deckImages);
        if (name.startsWith("on") || name === "is") throw new Error(`offline markup: unsupported ${where}`);
        if (resourceAttrs.has(name) && !(name === "src" && tag === "img" && image(value))) {
          throw new Error(`offline markup: unsupported resource ${where}=${JSON.stringify(value)}`);
        }
        if (name === "href" && !localFragment.test(value) &&
          !(tag === "a" && /^(https?:\/\/|mailto:|tel:)/i.test(value)) &&
          !(tag === "image" && image(value))) {
          throw new Error(`offline markup: unsupported resource ${where}=${JSON.stringify(value)}`);
        }
      }
    }
    if ("content" in node) visit((node as DefaultTreeAdapterMap["template"]).content);
    if ("childNodes" in node) node.childNodes.forEach(visit);
  }
  visit(parseFragment(fragment));
}

function isImage(value: string, deckImages?: ReadonlySet<string>) {
  return deckImages ? deckBitmap.test(value) || deckImages.has(value) : embeddedImage.test(value);
}
