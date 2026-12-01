import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { checkCSS, checkMarkup } from "./offline";

import { page } from "./document";

const woff2 = "data:font/woff2;base64," +
  readFileSync(new URL("./testdata/roboto-latin-400-normal.woff2", import.meta.url)).toString("base64");
const fontFace = (src: string) => `@font-face { font-family: Roboto; src: ${src} }`;

describe("offline resource verification", () => {
  it("accepts inline data images, fragment references and ordinary links", () => {
    expect(() => checkMarkup('<a href="https://example.invalid">Source</a><img src="data:image/png;base64,AAAA"><svg><use href="#symbol"></use></svg>')).not.toThrow();
    expect(() => checkCSS('svg { fill: url("#gradient") }', "chart")).not.toThrow();
  });
  it.each([false, true])("embeds WOFF2 in the document (interactive=%s)", interactive => {
    const css = fontFace(`url("${woff2}") format("woff2")`) +
      ".sample { font-family: Roboto }";
    const html = page("Test", '<p class="sample">Visible text</p>', css, "system", interactive);
    expect(html).toContain("font-src data:;");
    expect(html).toContain(css);
  });

  it.each([
    ["remote font", fontFace('url("https://example.invalid/report.woff2") format("woff2")')],
    ["relative font", fontFace("url(report.woff2)")],
    ["other font type", fontFace(`url(${woff2.replace("font/woff2", "font/woff")})`)],
    ["invalid WOFF2", fontFace("url(data:font/woff2;base64,AAAA)")],
    ["non-base64 font", fontFace("url(data:font/woff2,wOF2)")],
    ["font outside @font-face", `.sample { background: url(${woff2}) }`],
    ["font outside src", `@font-face { font-family: url(${woff2}) }`],
    ["font nested in a function", fontFace(`other(url(${woff2}))`)],
  ])("rejects %s", (_label, css) => {
    expect(() => checkCSS(css, "bundled CSS")).toThrow("external or unsupported CSS resource");
  });

  it.each([
    ['<img src="https://example.invalid/image.png">', "img"],
    ['<link rel="preload" as="image" href="https://example.invalid/external.png">', "external.png"],
    ['<svg><image xlink:href="other.svg#icon"></image></svg>', "href"],
    ['<style>@import "remote.css";</style>', "@import"],
    ['<template><iframe src="external.html"></iframe></template>', "iframe"],
    ['<a href="javascript:alert(1)">Click</a>', "href"],
    ['<div style="background:image-set(\'outside.png\' 1x)"></div>', "image-set"],
  ])("rejects resources in %s", (markup, hint) => {
    expect(() => checkMarkup(markup)).toThrow(hint);
  });
});
