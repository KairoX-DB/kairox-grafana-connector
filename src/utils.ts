/** Return the string list from a backend metadata resource response. */
export function parseListResponse(response: unknown): string[] {
  if (!response || typeof response !== 'object') {
    return [];
  }

  const results = (response as { results?: unknown }).results;
  if (!Array.isArray(results)) {
    return [];
  }

  return results.filter((item): item is string => typeof item === 'string');
}

/** Extract a readable message from unknown error shapes (FetchError, Error, string). */
export function extractErrorMessage(error: unknown): string {
  if (typeof error === 'string') {
    return error;
  }

  if (error && typeof error === 'object') {
    const candidate = error as {
      message?: unknown;
      data?: unknown;
      statusText?: unknown;
    };

    if (candidate.data && typeof candidate.data === 'object') {
      const data = candidate.data as { error?: unknown; message?: unknown };
      if (typeof data.error === 'string' && data.error) {
        return data.error;
      }
      if (typeof data.message === 'string' && data.message) {
        return data.message;
      }
    }

    if (typeof candidate.data === 'string' && candidate.data) {
      return candidate.data;
    }

    if (typeof candidate.message === 'string' && candidate.message) {
      return candidate.message;
    }
  }

  return 'Unknown error';
}
