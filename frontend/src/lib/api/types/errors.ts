/** One coded failure, as the server words it: the body of an error envelope, or a warning on a write. */
export interface ErrorBody {
  code: string;
  message: string;
  params?: Record<string, unknown>;
}

/** What a non-2xx response carries, when it carries JSON at all. */
export interface ErrorEnvelope {
  error?: Partial<ErrorBody>;
}
