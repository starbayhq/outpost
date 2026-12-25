// The fork still declares its types under the original package name, "domino".
declare module '@mixmark-io/domino' {
  export function createDocument(html: string): Document;
}
