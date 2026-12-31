import { getQueryClient } from "@/lib/queryClient";

/**
 * Makes a completed upload visible everywhere it should be: the open folder,
 * search results, per-file lookups, and storage totals. React Query would
 * otherwise keep serving the cached listing until its staleTime elapses, which
 * is why a new file used to appear only after a manual page refresh.
 */
export async function invalidateFilesAfterUpload() {
  const queryClient = getQueryClient();
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/files"] }),
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/files/{fileId}"] }),
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/files/statistics/drive"] }),
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/files/statistics/categories"] }),
  ]);
}
