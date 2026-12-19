import type { ApiFieldError, ApiProblemDetail } from '@/api/types';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly title: string;
  readonly detail: string;
  readonly errors?: ApiFieldError[];

  constructor(problem: ApiProblemDetail) {
    super(problem.detail || problem.title || `HTTP ${problem.status}`);
    this.name = 'ApiError';
    this.status = problem.status;
    this.code = problem.code ?? 'INTERNAL_ERROR';
    this.title = problem.title;
    this.detail = problem.detail;
    this.errors = problem.errors;
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}

const MUTATING_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

export interface RequestOptions extends Omit<RequestInit, 'body'> {
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined | null>;
}

function buildUrl(path: string, query?: RequestOptions['query']): string {
  if (!query) {
    return path;
  }
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== null && value !== '') {
      params.set(key, String(value));
    }
  }
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { body, query, headers: customHeaders, method = 'GET', ...rest } = options;
  const upperMethod = method.toUpperCase();
  const headers = new Headers(customHeaders);

  headers.set('Accept', 'application/json');

  if (MUTATING_METHODS.has(upperMethod)) {
    headers.set('X-Flow-CSRF', '1');
  }

  let serializedBody: BodyInit | undefined;
  if (body !== undefined) {
    if (body instanceof FormData || typeof body === 'string') {
      serializedBody = body;
    } else {
      headers.set('Content-Type', 'application/json');
      serializedBody = JSON.stringify(body);
    }
  }

  const response = await fetch(buildUrl(path, query), {
    ...rest,
    method: upperMethod,
    headers,
    body: serializedBody,
    credentials: 'include',
  });

  if (response.status === 204) {
    return undefined as T;
  }

  const contentType = response.headers.get('content-type') ?? '';
  const isJson = contentType.includes('json');

  if (!response.ok) {
    if (isJson) {
      try {
        const parsed = (await response.json()) as Partial<ApiProblemDetail>;
        throw new ApiError({
          title: parsed.title ?? response.statusText,
          status: parsed.status ?? response.status,
          detail: parsed.detail ?? parsed.title ?? response.statusText,
          code: parsed.code,
          errors: parsed.errors,
        });
      } catch (err) {
        if (err instanceof ApiError) {
          throw err;
        }
      }
    }
    const text = await response.text().catch(() => '');
    throw new ApiError({
      title: response.statusText || 'Request Error',
      status: response.status,
      detail: text || response.statusText || `HTTP ${response.status}`,
      code: response.status === 401 ? 'UNAUTHORIZED' : 'INTERNAL_ERROR',
    });
  }

  if (!isJson) {
    return undefined as T;
  }

  return (await response.json()) as T;
}

export function buildOAuthStartUrl(
  provider: string,
  params: {
    mode: 'login' | 'invite' | 'bind';
    invite_token?: string;
    username?: string;
    display_name?: string;
    redirect_to?: string;
  },
): string {
  return buildUrl(`/api/v1/auth/oauth/${encodeURIComponent(provider)}/start`, params);
}

function extractDispositionFilename(header: string | null, fallback: string): string {
  if (!header) return fallback;
  const utf8Match = /filename\*=UTF-8''([^;]+)/i.exec(header);
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1].trim());
    } catch {
      return utf8Match[1].trim();
    }
  }
  const plainMatch = /filename="?([^";]+)"?/i.exec(header);
  if (plainMatch?.[1]) {
    return plainMatch[1].trim();
  }
  return fallback;
}

/**
 * Executes a mutating JSON request that returns a downloadable file (e.g. readable JSON backup).
 */
export async function apiDownloadFile(
  path: string,
  options: { method?: 'GET' | 'POST'; body?: unknown; fallbackFilename: string },
): Promise<{ blob: Blob; filename: string }> {
  const method = (options.method ?? 'POST').toUpperCase();
  const headers = new Headers();
  headers.set('Accept', 'application/json');
  if (MUTATING_METHODS.has(method)) {
    headers.set('X-Flow-CSRF', '1');
  }

  let serializedBody: BodyInit | undefined;
  if (options.body !== undefined) {
    headers.set('Content-Type', 'application/json');
    serializedBody = JSON.stringify(options.body);
  }

  const response = await fetch(path, {
    method,
    headers,
    body: serializedBody,
    credentials: 'include',
  });

  if (!response.ok) {
    const contentType = response.headers.get('content-type') ?? '';
    if (contentType.includes('json')) {
      try {
        const parsed = (await response.json()) as Partial<ApiProblemDetail>;
        throw new ApiError({
          title: parsed.title ?? response.statusText,
          status: parsed.status ?? response.status,
          detail: parsed.detail ?? parsed.title ?? response.statusText,
          code: parsed.code,
          errors: parsed.errors,
        });
      } catch (err) {
        if (err instanceof ApiError) {
          throw err;
        }
      }
    }
    const text = await response.text().catch(() => '');
    throw new ApiError({
      title: response.statusText || 'Download Error',
      status: response.status,
      detail: text || response.statusText || `HTTP ${response.status}`,
      code: response.status === 401 ? 'UNAUTHORIZED' : 'INTERNAL_ERROR',
    });
  }

  const blob = await response.blob();
  const filename = extractDispositionFilename(
    response.headers.get('content-disposition'),
    options.fallbackFilename,
  );
  return { blob, filename };
}
