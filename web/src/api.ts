import { useClientService } from '@opencloud-eu/web-pkg'
import { createReaderApi, type ApiTransport, type ReaderApi } from './apiCore'

export { createReaderApi, apiError } from './apiCore'
export type { ReaderApi } from './apiCore'

export function useReaderApi(): ReaderApi {
  const client = useClientService()
  const http = client.httpAuthenticated
  const base = '/booksapi/api'
  const transport: ApiTransport = {
    get: async (path, params) => (await http.get(base + path, { params })).data,
    post: async (path, body) => (await http.post(base + path, body)).data,
    put: async (path, body) => (await http.put(base + path, body)).data,
    del: async (path, params) => (await http.delete(base + path, { params })).data,
    getBlob: async (path) => (await http.get(base + path, { responseType: 'blob' })).data as Blob
  }
  return createReaderApi(transport)
}
