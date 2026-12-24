declare module '*/vendor/foliate-js/view.js' {
  export function makeBook(file: File | Blob | string): Promise<any>
}

declare module '*/vendor/foliate-js/overlayer.js' {
  export const Overlayer: any
}
