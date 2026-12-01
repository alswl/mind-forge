declare module "*.css" { const text: string; export default text; }
declare module "*.txt" { const text: string; export default text; }

declare module "*?raw" {
  const source: string;
  export default source;
}
