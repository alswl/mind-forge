import { parseFragment, serialize, type DefaultTreeAdapterMap } from "parse5";
import { checkCSS, checkMarkup } from "./offline";

const { parse, generate, walk, ident } = require("css-tree") as typeof import("css-tree");
import type { Block as CSSBlock, CssNode, Rule } from "css-tree";

interface DeckCall {
  implementation: string;
  series: { label: string; value: number }[];
  mark?: string;
  caption?: string;
}

interface DeckBlock {
  kind: string;
  location: string;
  payload?: string;
  call?: DeckCall;
  assets?: Record<string, string>;
}

export interface DeckPage {
  id: string;
  title?: string;
  blocks: DeckBlock[];
}

type Fragment = DefaultTreeAdapterMap["documentFragment"];
type Element = DefaultTreeAdapterMap["element"];

const blocked = new Set(["style", "form", "button", "input", "select", "textarea", "option", "optgroup",
  "fieldset", "label", "datalist", "template", "noscript", "foreignobject", "discard"]);
const idRefs = new Set(["aria-activedescendant", "aria-controls", "aria-describedby", "aria-details", "aria-errormessage",
  "aria-flowto", "aria-labelledby", "aria-owns", "headers", "for"]);
const paint = new Set(["fill", "stroke", "filter", "mask", "clip-path", "marker", "marker-start", "marker-mid",
  "marker-end", "cursor", "shape-inside", "shape-subtract"]);

function escape(value: string) {
  return value.replace(/[&<>"']/g, char => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[char]!);
}

function chart(call: DeckCall | undefined) {
  if (call?.implementation !== "builtin/bar-chart-v1" || !call.series.length) {
    throw new Error("unsupported deck render call");
  }
  const rows = call.series;
  let min = 0, max = 0;
  for (const { value } of rows) {
    if (!Number.isFinite(value)) throw new Error("invalid bar value");
    min = Math.min(min, value);
    max = Math.max(max, value);
  }
  const magnitude = Math.max(-min, max, 1);
  const low = min / magnitude;
  const domain = max / magnitude - low || 1;
  const x = (value: number) => 124 + 276 * (value / magnitude - low) / domain;
  const zero = x(0);
  const bars = rows.map(({ label, value }, index) => {
    const y = index * 32 + 2;
    return `<text x="4" y="${y + 15}">${escape(label)}</text>` +
      `<rect x="${Math.min(zero, x(value))}" y="${y}" width="${Math.abs(x(value) - zero)}" height="20" fill="#375ae0"></rect>` +
      `<text x="410" y="${y + 15}">${value}</text>`;
  }).join("");
  const mark = call.mark ? `<img alt="" src="${escape(call.mark)}">` : "";
  const caption = call.caption ? escape(call.caption) : "";
  return `<figure><svg viewBox="0 0 500 ${32 * rows.length}" role="img" aria-label="Bar chart">${bars}</svg>` +
    (mark || caption ? `<figcaption>${mark}${caption}</figcaption>` : "") + "</figure>";
}

function visit(fragment: Fragment | Element, callback: (node: Element) => void) {
  for (const child of fragment.childNodes) {
    if ("tagName" in child) {
      callback(child);
      visit(child, callback);
    }
  }
}

function at<T>(location: string, action: () => T): T {
  try {
    return action();
  } catch (error) {
    throw new Error(`${location}: ${error instanceof Error ? error.message : String(error)}`);
  }
}

function reference(ids: Map<string, string>, value: string) {
  const id = ids.get(value);
  if (!id) throw new Error(`unknown page-local ID ${JSON.stringify(value)}`);
  return id;
}

function rewriteCSSValues(tree: CssNode, ids: Map<string, string>) {
  walk(tree, node => {
    if (node.type === "Url" && node.value.startsWith("#")) node.value = "#" + reference(ids, node.value.slice(1));
    if (node.type === "Function" && /^(?:url|image|(?:-webkit-)?image-set|src|paint|(?:-moz-)?element|attr)$/i.test(ident.decode(node.name))) {
      throw new Error(`unsupported CSS function ${node.name}`);
    }
    if (node.type === "Raw") throw new Error("unsupported raw CSS");
  });
}

type Resource = (name: string) => string;

function resourceURL(value: string, resource: Resource) {
  if (!value || value.startsWith("#") || /^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(value)) return value;
  return resource(value);
}

function parseResourceCSS(source: string, context: "stylesheet" | "declarationList" | "value", resource: Resource) {
  const tree = parse(source, { context, onParseError(error) { throw error; } });
  walk(tree, node => {
    if (node.type === "Url") node.value = resourceURL(node.value, resource);
  });
  return tree;
}

function rewriteResources(fragment: Fragment, resource: Resource) {
  visit(fragment, node => {
    for (const attr of node.attrs) {
      if ((node.tagName === "img" && attr.name === "src") ||
        (node.tagName === "image" && node.namespaceURI.endsWith("/svg") && attr.name === "href")) {
        attr.value = resourceURL(attr.value, resource);
      } else if (attr.name === "style") {
        attr.value = generate(parseResourceCSS(attr.value, "declarationList", resource));
      } else if (paint.has(attr.name) && /url|\\/i.test(attr.value)) {
        attr.value = generate(parseResourceCSS(attr.value, "value", resource));
      }
    }
  });
}

export function deckResources(pages: DeckPage[]) {
  return pages.map(page => page.blocks.map(block => at(block.location, () => {
    const refs = new Set<string>();
    const collect = (name: string) => {
      refs.add(name);
      return name;
    };
    if (block.kind === "mf-css") parseResourceCSS(block.payload ?? "", "stylesheet", collect);
    else rewriteResources(parseBlock(block), collect);
    return [...refs];
  })));
}

export function deckImages(pages: DeckPage[]) {
  return new Set(pages.flatMap(page => page.blocks.flatMap(block => [
    ...Object.values(block.assets ?? {}), block.call?.mark ?? "",
  ])).filter(value => value.startsWith("data:image/svg+xml;base64,")));
}

function boundResource(block: DeckBlock): Resource {
  return name => {
    if (!Object.hasOwn(block.assets ?? {}, name)) throw new Error(`unresolved local resource ${JSON.stringify(name)}`);
    return block.assets![name];
  };
}

function declarations(block: CSSBlock) {
  if (block.children.some(node => node.type !== "Declaration")) {
    throw new Error("expected CSS declarations");
  }
}

function scopedCSS(source: string, pageID: string, ids: Map<string, string>, resource: Resource) {
  const tree = parseResourceCSS(source, "stylesheet", resource);
  if (tree.type !== "StyleSheet") throw new Error("expected a stylesheet");
  function scopeRule(rule: Rule) {
    if (rule.prelude.type !== "SelectorList") throw new Error("unsupported CSS selector");
    declarations(rule.block);
    rule.prelude.children.forEach(selector => {
      if (selector.type !== "Selector") throw new Error("expected a CSS selector");
      if (selector.children.first?.type === "Combinator") throw new Error("unsupported relative CSS selector");
      walk(selector, node => {
        if (node.type === "NestingSelector" || (node.type === "PseudoClassSelector" &&
          /^(?:root|scope|host|host-context|global)$/i.test(ident.decode(node.name)))) {
          throw new Error("unsupported CSS selector outside page scope");
        }
        if (node.type === "IdSelector") node.name = reference(ids, ident.decode(node.name));
        if (node.type === "AttributeSelector" && ["id", "for", "href", "aria-labelledby", "aria-describedby"].includes(ident.decode(node.name.name))) {
          throw new Error("use an ID selector for namespaced attributes");
        }
      });
      const prefix = parse(`:where([data-mf-page="${pageID}"]) `, { context: "selector" });
      if (prefix.type !== "Selector") throw new Error("invalid page selector");
      selector.children.prependData({ type: "Combinator", name: " " });
      selector.children.prependList(prefix.children);
    });
  }
  function scope(node: CssNode) {
    if (node.type === "Rule") {
      scopeRule(node);
      return;
    }
    if (node.type === "Atrule" && ["media", "supports"].includes(node.name.toLowerCase()) && node.prelude && node.block) {
      node.block.children.forEach(scope);
      return;
    }
    throw new Error("unsupported CSS rule");
  }
  tree.children.forEach(scope);
  rewriteCSSValues(tree, ids);
  const css = generate(tree);
  if (/<\s*\/\s*style/i.test(css)) throw new Error("unsupported CSS style closing tag");
  return css;
}

const screenOnlyImportant = /^(?:all|position|(?:min-|max-)?(?:height|block-size)|overflow(?:-[xy]|-block|-inline)?|contain|content-visibility|clip-path)$/i;

// Inline important declarations otherwise outrank the shell's print rules.
function inlineCSS(source: string, ids: Map<string, string>, context: "declarationList" | "value",
  screen?: (style: string) => void) {
  const tree = parse(source, { context, onParseError(error) { throw error; } });
  rewriteCSSValues(tree, ids);
  if (tree.type === "DeclarationList") {
    const moved: string[] = [];
    tree.children.forEach((node, item) => {
      if (node.type !== "Declaration") throw new Error("expected inline CSS declarations");
      if (screen && node.important && screenOnlyImportant.test(ident.decode(node.property))) {
        moved.push(generate(node));
        tree.children.remove(item);
      }
    });
    if (screen && moved.length) screen(moved.join(";"));
  }
  return generate(tree);
}

function parseBlock(block: DeckBlock) {
  if (block.kind === "mf-render") return parseFragment(chart(block.call));
  if (block.kind === "markdown" || block.kind === "mf-html") return parseFragment(block.payload ?? "");
  throw new Error(`unknown deck block ${JSON.stringify(block.kind)}`);
}

function renderPage(page: DeckPage, images: ReadonlySet<string>) {
  if (!/^[a-z][a-z0-9-]*$/.test(page.id)) throw new Error("invalid deck page ID");
  const ids = new Map<string, string>();
  const screenStyles: string[] = [];
  const fragments = page.blocks.filter(block => block.kind !== "mf-css").map(block => {
    return { block, fragment: at(block.location, () => parseBlock(block)) };
  });
  for (const { block, fragment } of fragments) {
    at(block.location, () => visit(fragment, node => {
      const tag = node.tagName.toLowerCase();
      if (blocked.has(tag)) throw new Error(`unsupported <${tag}> element`);
      for (const attr of node.attrs) {
        if (attr.name === "data-mf-page" || attr.name === "data-mf-screen-style" ||
          (attr.prefix === "xml" && attr.name === "base")) {
          throw new Error(`reserved attribute ${attr.name}`);
        }
        if (attr.name !== "id") continue;
        if (!attr.value || /\s/.test(attr.value)) throw new Error("invalid empty or whitespace-containing ID");
        if (ids.has(attr.value)) throw new Error(`duplicate page-local ID ${JSON.stringify(attr.value)}`);
        const id = `mf_deck_${page.id.length}-${page.id}-${Buffer.from(attr.value).toString("hex")}`;
        ids.set(attr.value, id);
        attr.value = id;
      }
    }));
  }

  const html = fragments.map(({ block, fragment }) => at(block.location, () => {
    rewriteResources(fragment, boundResource(block));
    visit(fragment, node => {
      for (const attr of node.attrs) {
        if (idRefs.has(attr.name)) {
          attr.value = attr.value.trim().split(/\s+/).map(id => reference(ids, id)).join(" ");
        } else if (attr.name === "href" && attr.value.startsWith("#") && attr.value.length > 1) {
          let id = attr.value.slice(1);
          try { id = decodeURIComponent(id); } catch { /* Retain the original fragment. */ }
          if (ids.has(id) || node.namespaceURI.endsWith("/svg")) attr.value = "#" + reference(ids, id);
        } else if (attr.name === "style") {
          const parent = node.parentNode;
          const insideSVG = parent && "namespaceURI" in parent && parent.namespaceURI.endsWith("/svg");
          attr.value = inlineCSS(attr.value, ids, "declarationList", insideSVG ? undefined : style => {
            if (/<\s*\/\s*style/i.test(style)) throw new Error("unsupported CSS style closing tag");
            const key = String(screenStyles.length);
            node.attrs.push({ name: "data-mf-screen-style", value: key });
            screenStyles.push(`[data-mf-page="${page.id}"] [data-mf-screen-style="${key}"]{${style}}`);
          });
        } else if (paint.has(attr.name) && /url|\\/i.test(attr.value)) {
          attr.value = inlineCSS(attr.value, ids, "value");
          checkCSS(`${attr.name}:${attr.value}`, attr.name, true, images);
        }
      }
    });
    const html = serialize(fragment);
    checkMarkup(html, images);
    return html;
  })).join("");
  const css = page.blocks.filter(block => block.kind === "mf-css").map(block => at(block.location, () => {
    const source = block.payload ?? "";
    const stylesheet = scopedCSS(source, page.id, ids, boundResource(block));
    checkCSS(stylesheet, "page stylesheet", false, images);
    return stylesheet;
  })).join("\n");
  const title = `<h2 tabindex="-1">${escape(page.title ?? page.id).replaceAll("\r", "&#13;")}</h2>`;
  return { id: page.id, html: `<section id="${page.id}" data-mf-page="${page.id}">${title}${html}</section>`, css,
    screenCSS: screenStyles.join("\n") };
}

export function renderDeck(pages: DeckPage[]) {
  const images = deckImages(pages);
  return pages.map(page => renderPage(page, images));
}
