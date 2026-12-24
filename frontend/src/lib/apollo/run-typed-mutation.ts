import {
  classifyAndLogAuthOutcome,
  type MutationAuthKind,
  type MutationCatchOutcome,
} from "./errors";

export type TypedMutationSpec<Payload, Outcome extends { status: string }> = {
  scope: string; // log prefix without brackets, e.g. "useRoleMutations"
  op: string; // operation name for log lines, e.g. "createRole"
  extra?: Record<string, unknown>; // ids added to every log line; never user text
  run: () => Promise<{ payload: Payload | null | undefined; error?: unknown }>;
  onPayload: (payload: Payload) => Outcome | undefined | Promise<Outcome | undefined>;
  unexpected: Outcome; // returned when onPayload does not recognise the payload
};

export async function runTypedMutation<
  Payload,
  Outcome extends { status: string },
  Kind extends MutationAuthKind = MutationAuthKind,
>(spec: TypedMutationSpec<Payload, Outcome>): Promise<Outcome | MutationCatchOutcome<Kind>> {
  const { scope, op, extra } = spec;
  try {
    const { payload, error } = await spec.run();
    if (payload != null) {
      const outcome = await spec.onPayload(payload);
      if (outcome !== undefined) return outcome;
    }
    if (error) return classifyAndLogAuthOutcome<Kind>(error, scope, op, extra);

    const typename =
      payload !== null &&
      typeof payload === "object" &&
      "__typename" in payload &&
      typeof payload.__typename === "string"
        ? payload.__typename
        : null;
    console.warn(`[${scope}] unexpected ${op} payload`, { ...extra, typename });
    return spec.unexpected;
  } catch (err) {
    return classifyAndLogAuthOutcome<Kind>(err, scope, op, extra);
  }
}
