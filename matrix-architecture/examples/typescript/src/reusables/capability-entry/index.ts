import { z } from "zod";
import { audit } from "../audit/index.ts";

export interface Queryable {
  query<T>(sql: string, params?: unknown[]): Promise<T[]>;
}

export interface Db extends Queryable {
  /** Rolls back prior writes if fn throws an exception. */
  transaction<T>(fn: (tx: Queryable) => Promise<T>): Promise<T>;
}

export interface Actor {
  id: string;
  permissions: readonly string[];
}

export interface Context {
  db: Db;
  actor: Actor;
  /** Reports failures that do not alter the call outcome to operators. */
  reportUnexpected(cause: unknown): void;
}

/** Errors returned by shared entry point logic. Do not declare per capability. */
export type CommonError = "FORBIDDEN" | "INVALID_INPUT";

export type Result<T, E extends string> =
  | { ok: true; value: T }
  | { ok: false; error: E | CommonError };

/** Thrown inside a procedure to signal a declared capability error. */
export class CapabilityError extends Error {
  readonly code: string;

  constructor(code: string) {
    super(code);
    this.code = code;
  }
}

interface Declaration<I extends z.ZodType, O extends z.ZodType, E extends string> {
  name: string;
  description: string;
  input: I;
  output: O;
  errors: readonly E[];
  permission: string;
  /** Whether business data is mutated, including via reusables. */
  mutates: boolean;
  reads: readonly string[];
  writes: readonly string[];
}

interface Definition<I extends z.ZodType, O extends z.ZodType, E extends string>
  extends Declaration<I, O, E> {
  run(input: z.output<I>, ctx: Context): Promise<z.input<O>>;
}

export interface Capability<
  I extends z.ZodType = z.ZodType,
  O extends z.ZodType = z.ZodType,
  E extends string = string,
> extends Declaration<I, O, E> {
  execute(input: unknown, ctx: Context): Promise<Result<z.output<O>, E>>;
}

/**
 * Defines a capability. The returned object omits the procedure body,
 * so callers cannot bypass permission and input validation.
 *
 * `execute` returns declared errors as results and throws unexpected errors.
 * Audit logging is implicitly applied to capabilities declared with `mutates: true`.
 * If audit logging fails, the failure is reported and the procedure's outcome is preserved,
 * because throwing after writes commit could cause duplicate writes on caller retries.
 */
export function defineCapability<
  I extends z.ZodType,
  O extends z.ZodType,
  const E extends string,
>({ run, ...declaration }: Definition<I, O, E>): Capability<I, O, E> {
  const { name, input, output, errors, permission, mutates } = declaration;

  async function check(
    rawInput: unknown,
    ctx: Context,
  ): Promise<Result<z.output<O>, E>> {
    if (!ctx.actor.permissions.includes(permission)) {
      return { ok: false, error: "FORBIDDEN" };
    }
    const parsed = input.safeParse(rawInput);
    if (!parsed.success) return { ok: false, error: "INVALID_INPUT" };

    try {
      return { ok: true, value: output.parse(await run(parsed.data, ctx)) };
    } catch (cause) {
      const declared =
        cause instanceof CapabilityError &&
        errors.find((code) => code === cause.code);
      if (!declared) throw cause;
      return { ok: false, error: declared };
    }
  }

  return {
    ...declaration,
    async execute(rawInput, ctx) {
      const record = (outcome: string) =>
        mutates
          ? audit
              .record(ctx.db, { capability: name, actorId: ctx.actor.id, outcome })
              .catch((cause: unknown) => ctx.reportUnexpected(cause))
          : undefined;

      let result: Result<z.output<O>, E>;
      try {
        result = await check(rawInput, ctx);
      } catch (cause) {
        await record("UNEXPECTED");
        throw cause;
      }
      await record(result.ok ? "OK" : result.error);
      return result;
    },
  };
}
