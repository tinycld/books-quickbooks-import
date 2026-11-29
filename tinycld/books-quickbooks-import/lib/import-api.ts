import type { InspectResponse } from '@tinycld/app-generated/books-quickbooks-import-api'
import type { PickedFile } from '@tinycld/core/file-viewer/picked-file'
import { uploadFormDataWithProgress } from '@tinycld/core/file-viewer/upload-file'
import { pb } from '@tinycld/core/lib/pocketbase'
import type { KindId } from './kinds'

const INSPECT_PATH = '/api/books-quickbooks-import/inspect'

// Sends one file to the inspect route. With `kind` the server reads the file as that
// kind (the "Use as" picker); without it the server recognises the kind from the
// headings. A refusal of the server rejects with core's UploadError (its status tells a
// 4xx refusal from a server fault); a network failure rejects with a TypeError.
export async function inspectFile(file: PickedFile, kind?: KindId): Promise<InspectResponse> {
    const formData = new FormData()
    formData.append('file', file.file, file.name)
    if (kind) formData.append('kind', kind)
    const answer = await uploadFormDataWithProgress({
        url: pb.buildURL(INSPECT_PATH),
        formData,
        authToken: pb.authStore.token ?? '',
    })
    return answer as InspectResponse
}
